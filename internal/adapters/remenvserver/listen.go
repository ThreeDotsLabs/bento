package remenvserver

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

const maxSocketPath = 100

func SocketPath(home string) string {
	p := filepath.Join(home, remenv.SocketPath())
	if len(p) <= maxSocketPath {
		return p
	}
	if rt := os.Getenv("XDG_RUNTIME_DIR"); rt != "" {
		return filepath.Join(rt, "bento", remenv.SocketName)
	}
	return p
}

func StateDir(home string) string { return filepath.Join(home, remenv.StateDir) }

func privateDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a folder", dir)
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok && int(st.Uid) != os.Getuid() {
		return fmt.Errorf("%s belongs to uid %d, not to this account", dir, st.Uid)
	}
	if info.Mode().Perm() != 0o700 {
		return os.Chmod(dir, 0o700)
	}
	return nil
}

func Listen(home string) (net.Listener, error) {
	l, err := listenSystemd()
	if err != nil {
		return nil, err
	}
	if l == nil {
		if l, err = listenFile(SocketPath(home)); err != nil {
			return nil, err
		}
	}
	return newPeerListener(l), nil
}

func newPeerListener(l net.Listener) *peerListener {
	return &peerListener{Listener: l, uid: os.Getuid()}
}

func listenFile(p string) (net.Listener, error) {
	if err := privateDir(filepath.Dir(p)); err != nil {
		return nil, err
	}
	unlock, err := lockFile(p + ".lock")
	if err != nil {
		return nil, err
	}
	defer unlock()
	if _, err := os.Lstat(p); err == nil {
		if c, err := net.DialTimeout("unix", p, time.Second); err == nil {
			_ = c.Close()
			return nil, fmt.Errorf("a server already listens on %s", p)
		}
		if err := os.Remove(p); err != nil {
			return nil, err
		}
	}
	old := syscall.Umask(0o177)
	l, err := net.Listen("unix", p)
	syscall.Umask(old)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(p, 0o600); err != nil {
		_ = l.Close()
		return nil, err
	}
	return l, nil
}

func listenSystemd() (net.Listener, error) {
	if os.Getenv("LISTEN_PID") != strconv.Itoa(os.Getpid()) || os.Getenv("LISTEN_FDS") != "1" {
		return nil, nil
	}
	_ = os.Unsetenv("LISTEN_PID")
	_ = os.Unsetenv("LISTEN_FDS")
	_ = os.Unsetenv("LISTEN_FDNAMES")
	f := os.NewFile(3, "bento-server.socket")
	l, err := net.FileListener(f)
	_ = f.Close()
	if err != nil {
		return nil, err
	}
	if l.Addr().Network() != "unix" {
		_ = l.Close()
		return nil, errors.New("systemd handed over a socket that is not a socket file: refused")
	}
	return l, nil
}

type peerListener struct {
	net.Listener
	uid     int
	refused atomic.Int32
}

func (l *peerListener) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		uc, ok := c.(*net.UnixConn)
		if !ok {
			_ = c.Close()
			continue
		}
		uid, err := PeerUID(uc)
		if err != nil || uid != l.uid || !peerBesideServer(uc) {
			l.refused.Add(1)
			_ = c.Close()
			continue
		}
		return c, nil
	}
}

func inServersPIDNS(proc string, pid int) bool {
	depth := func(who string) int {
		b, err := os.ReadFile(filepath.Join(proc, who, "status"))
		if err != nil {
			return -1
		}
		for _, line := range strings.Split(string(b), "\n") {
			if rest, ok := strings.CutPrefix(line, "NSpid:"); ok {
				return len(strings.Fields(rest))
			}
		}
		return -1
	}
	own := depth("self")
	return own > 0 && depth(strconv.Itoa(pid)) == own
}

func isNotExist(err error) bool { return errors.Is(err, fs.ErrNotExist) }
