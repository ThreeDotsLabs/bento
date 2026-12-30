package remenvserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"syscall"

	"golang.org/x/sys/unix"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"

	"github.com/ThreeDotsLabs/bento/internal/procargs"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

type HandPart interface {
	Freeze() (Frozen, error)
}

type Frozen struct {
	State, Secrets json.RawMessage
	FDs            []int
	Resume         func()
}

type HelperNext func(program string) (args func(stateFD, secretsFD int) []string, err error)

func (s *Server) Handed() (state, secrets json.RawMessage) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, secrets = s.handedPart, s.handedPartSecrets
	s.handedPart, s.handedPartSecrets = nil, nil
	return state, secrets
}

type peerAddr struct {
	net.Addr
	pid int
}

type pidConn struct {
	net.Conn
	addr peerAddr
}

func (c pidConn) RemoteAddr() net.Addr { return c.addr }

func ConnPID(c net.Conn) int {
	if at, ok := c.RemoteAddr().(peerAddr); ok {
		return at.pid
	}
	return 0
}

func (s *Server) withPeerPID(c net.Conn) net.Conn {
	uc, ok := c.(*net.UnixConn)
	if !s.Helper || !ok {
		return c
	}
	pid, err := PeerPID(uc)
	if err != nil {
		return c
	}
	return pidConn{Conn: c, addr: peerAddr{Addr: c.RemoteAddr(), pid: pid}}
}

type helperRemEnvService struct {
	remenvv1.UnimplementedRemEnvServer
	s *Server
}

func (x helperRemEnvService) HandOver(ctx context.Context, r *remenvv1.HandOverRequest) (*remenvv1.HandOverReply, error) {
	p, _ := peer.FromContext(ctx)
	pa, ok := p.Addr.(peerAddr)
	if !ok {
		return nil, status.Error(codes.PermissionDenied, "Bento's daemon can't tell which Bento asked")
	}
	if err := x.s.handOverHelper(r.GetProgram(), pa.pid); err != nil {
		return nil, status.Error(codes.FailedPrecondition, err.Error())
	}
	return &remenvv1.HandOverReply{}, nil
}

func (s *Server) handOverHelper(program string, asker int) error {
	if s.HelperNext == nil {
		return errors.New("this daemon can't hand over")
	}
	s.Log.Printf("asked by process %d to hand over to %s", asker, program)
	if err := checkHelperNext(program, asker); err != nil {
		return err
	}
	args, err := s.HelperNext(program)
	if err != nil {
		return err
	}
	h, err := s.freezeFor(true)
	if err != nil {
		return err
	}
	s.Log.Printf("handing over to %s, started as a process of its own", program)
	pid := 0
	err = s.execWithin(h, program, func() error {
		var err error
		if pid, err = helperSpawn(program, args, h, s.stateDir()); err != nil {
			return err
		}
		return errHandedToSuccessor
	})
	if errors.Is(err, errHandedInProcess) {
		return nil
	}
	if errors.Is(err, errHandedToSuccessor) {
		s.retire(h, pid)
		return nil
	}
	h.resume()
	s.Log.Printf("the hand-over failed, serving on: %v", err)
	return fmt.Errorf("Bento's daemon didn't hand over and serves on: %w", err)
}

func checkHelperNext(program string, asker int) error {
	if !filepath.IsAbs(program) || filepath.Clean(program) != program {
		return fmt.Errorf("%s is no absolute path", program)
	}
	exe, err := procargs.Exec(asker)
	if err != nil {
		return fmt.Errorf("the program of the process that asked: %w", err)
	}
	fi, err := os.Stat(program)
	if err != nil {
		return err
	}
	ei, err := os.Stat(exe)
	if err != nil || !os.SameFile(fi, ei) {
		return fmt.Errorf("%s is not the program of the process that asked", program)
	}
	if !fi.Mode().IsRegular() || fi.Mode().Perm()&0o022 != 0 {
		return fmt.Errorf("%s is no program of this user's alone", program)
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); !ok || int(st.Uid) != os.Getuid() {
		return fmt.Errorf("%s isn't this user's", program)
	}
	return nil
}

var helperSpawn = spawnHelperHandOver

var errHandedToSuccessor = errors.New("handed over to a successor process")

const maxHelperSecrets = 4 << 20

func helperHandFDs(h *handing, dir string) (stateFD, secretsFD int, done func(), err error) {
	state, secrets, err := handBytes(h)
	if err != nil {
		return -1, -1, nil, err
	}
	if len(secrets) > maxHelperSecrets {
		return -1, -1, nil, fmt.Errorf("%d bytes of keys and tokens: at most %d go over an update in place", len(secrets), maxHelperSecrets)
	}
	f, err := os.CreateTemp(dir, ".handover-")
	if err != nil {
		return -1, -1, nil, fmt.Errorf("making the hand-over's file: %w", err)
	}
	defer f.Close()
	if err := os.Remove(f.Name()); err != nil {
		return -1, -1, nil, err
	}
	if _, err := f.Write(state); err != nil {
		return -1, -1, nil, err
	}
	if _, err := f.Seek(0, 0); err != nil {
		return -1, -1, nil, err
	}
	stateFD, err = dupOf(f)
	if err != nil {
		return -1, -1, nil, err
	}
	pair, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err != nil {
		_ = unix.Close(stateFD)
		return -1, -1, nil, fmt.Errorf("making the hand-over's socket pair: %w", err)
	}
	unix.CloseOnExec(pair[0])
	for _, fd := range pair {
		_ = unix.SetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_SNDBUF, maxHelperSecrets+64<<10)
		_ = unix.SetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_RCVBUF, maxHelperSecrets+64<<10)
	}
	done = func() {
		_ = unix.Close(stateFD)
		_ = unix.Close(pair[1])
	}
	if err := writeAllNow(pair[0], secrets); err != nil {
		_ = unix.Close(pair[0])
		done()
		return -1, -1, nil, fmt.Errorf("handing over the keys: %w", err)
	}
	_ = unix.Close(pair[0])
	return stateFD, pair[1], done, nil
}

func spawnHelperHandOver(program string, args func(stateFD, secretsFD int) []string, h *handing, dir string) (int, error) {
	stateFD, secretsFD, done, err := helperHandFDs(h, dir)
	if err != nil {
		return 0, err
	}
	defer done()
	handed := append(slices.Clone(h.fds), stateFD, secretsFD)
	top := 2
	for _, fd := range handed {
		unix.CloseOnExec(fd)
		top = max(top, fd)
	}
	files := make([]uintptr, top+1)
	for i := range files {
		files[i] = ^uintptr(0)
	}
	files[0], files[1], files[2] = 0, 1, 2
	for _, fd := range handed {
		files[fd] = uintptr(fd)
	}
	pid := 0
	err = h.execNow(func() error {
		h.letForks()
		var err error
		pid, err = syscall.ForkExec(program, args(stateFD, secretsFD), &syscall.ProcAttr{Env: handEnv(), Files: files, Sys: &syscall.SysProcAttr{Setsid: true}})
		return err
	})
	return pid, err
}
