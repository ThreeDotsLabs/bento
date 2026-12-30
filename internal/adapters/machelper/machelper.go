package machelper

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/remenvserver"
	"github.com/ThreeDotsLabs/bento/internal/adapters/sshremenv"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/helper"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"

	"golang.org/x/sys/unix"
)

const LogName = "helper.log"

const startLock = "start.lock"

const liveLock = "helper.live"

func holdLive(dir string) error {
	f, err := os.OpenFile(filepath.Join(dir, liveLock), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return fmt.Errorf("another daemon serves %s: %w", dir, err)
	}
	liveHeld = f
	writeLivePID(f)
	return nil
}

func writeLivePID(f *os.File) {
	if err := f.Truncate(0); err != nil {
		return
	}
	_, _ = f.WriteAt([]byte(strconv.Itoa(os.Getpid())+"\n"), 0)
}

func livePID(dir string) int {
	if !liveTaken(dir) {
		return 0
	}
	b, err := os.ReadFile(filepath.Join(dir, liveLock))
	if err != nil {
		return 0
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || pid <= 1 || pid == os.Getpid() {
		return 0
	}
	return pid
}

func takeLive(fd int) {
	unix.CloseOnExec(fd)
	liveHeld = os.NewFile(uintptr(fd), liveLock)
}

var liveHeld *os.File

func liveTaken(dir string) bool {
	f, err := os.OpenFile(filepath.Join(dir, liveLock), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return false
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return true
	}
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return false
}

func SocketPath(dir string) string { return filepath.Join(dir, helper.SocketName) }

type Options struct {
	Dir                 string
	Program             string
	IdleEnd             time.Duration
	AttachWait          time.Duration
	Log                 *log.Logger
	Desk                helper.Desk
	MarkWait, StopCheck time.Duration
	Revision            uint64
	Build               string
	Args                []string
	NoLiveLock          bool
	Handover            *Handover
	ClearLid            func() error
	HoldIdle            func(d time.Duration) (drop func(), err error)
	Now                 func() time.Time
	DialApp             func(target string) (net.Conn, error)
	KeepSignIn          func(helper.SignIn) error
	ReadKey             func(ctx context.Context, source []byte) (helper.KeptKey, error)
}

const CrashLogName = "helper-crash.log"

type Handover struct{ State, Secrets int }

func Serve(ctx context.Context, o Options) error {
	if o.IdleEnd == 0 {
		o.IdleEnd = helper.IdleEnd
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	if o.Revision == 0 {
		o.Revision = remenvapi.Revision
	}
	var rl *relay
	s := &remenvserver.Server{Home: home, Dir: o.Dir, Helper: true, Revision: o.Revision, Program: o.Program, Log: o.Log, Build: o.Build,
		Relay: func(c net.Conn, br *bufio.Reader, at *remenvv1.AttachRelay) { rl.serveAttach(c, br, at) }}
	var l net.Listener
	if o.Handover != nil {
		if l, err = remenvserver.ResumeHelper(s, o.Handover.State, o.Handover.Secrets); err != nil {
			return err
		}
		state, secrets := s.Handed()
		if rl, err = resumeRelay(state, secrets, s.AppKept()); err != nil {
			return err
		}
		if liveHeld == nil && !o.NoLiveLock {
			if err := holdLive(o.Dir); err != nil && o.Log != nil {
				o.Log.Printf("bento's helper: its folder's lock: %v", err)
			}
		}
		if o.Log != nil {
			o.Log.Printf("bento's helper %d (%s) took over from the helper before: %d terminals", os.Getpid(), o.Build, s.Keeps())
			o.Log.Printf("took over the relay on %s: %d waiting, %d told", rl.addr(), len(rl.held), len(rl.told.Hooks()))
		}
	} else {
		if !o.NoLiveLock {
			if err := holdLive(o.Dir); err != nil {
				return err
			}
		}
		if rl, err = newRelay(); err != nil {
			return err
		}
		if err := s.Open(); err != nil {
			return err
		}
		if l, err = remenvserver.ListenAt(SocketPath(o.Dir)); err != nil {
			return err
		}
		if o.Log != nil {
			o.Log.Printf("bento's helper %d (%s) started fresh", os.Getpid(), o.Build)
		}
	}
	defer rl.close()
	rl.usage = s
	rl.clock, rl.dial = o.Now, o.DialApp
	rl.attachWait = attachWait
	if o.AttachWait > 0 {
		rl.attachWait = o.AttachWait
	}
	if o.Args != nil {
		s.HandPart, s.HelperNext = rl, o.next(o.Revision)
		s.Retired = o.retired(rl)
	}
	s.Serves = []string{remenvapi.HelperGatewayModel, remenvapi.HelperHTTPS, remenvapi.HelperResponses, remenvapi.HelperRenewal, remenvapi.HelperMCP, remenvapi.HelperUsage, remenvapi.HelperRenewsAlways}
	if o.ClearLid != nil {
		s.Serves = append(s.Serves, remenvapi.HelperLid)
		rl.lid = newLidGuard(o.ClearLid, rl.now)
		if o.HoldIdle != nil {
			s.Serves = append(s.Serves, remenvapi.HelperAwakeHandOver)
			rl.lid.holdIdle = o.HoldIdle
		}
		rl.lid.log = o.Log
		rl.lid.take(rl.handedLid)
		defer rl.lid.end()
		go rl.lid.watch(ctx)
	}
	rl.kept = s.AppKept
	rl.keepSignIn = o.KeepSignIn
	rl.readKey = o.ReadKey
	rl.termDone = s.TerminalDone
	if svcs := rl.keptServices(); len(svcs) > 0 {
		rl.holdServices(svcs)
	}
	if rl.since.IsZero() {
		rl.since = time.Now()
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if o.Desk != nil {
		rl.desk = newDesk(o.Desk, func(ids []string) {
			for _, id := range ids {
				s.CloseTerminal(id)
			}
		})
		rl.desk.looks = s.Looks
		rl.desk.since = rl.since
		rl.desk.folder = stateFolderWords(o.Dir)
		if o.MarkWait > 0 {
			rl.desk.wait = o.MarkWait
		}
		if o.StopCheck > 0 {
			rl.desk.checkAfter = o.StopCheck
		}
		rl.desk.quit = func(ended []string) {
			keepEndedFromMark(o.Dir, ended)
			if o.Log != nil {
				o.Log.Printf("bento's helper %d: Stop Everything from its mark ended %d terminals: ending", os.Getpid(), len(ended))
			}
			cancel()
		}
		rl.desk.take(rl.handedDesk)
		if o.Handover == nil {
			rl.desk.take(&deskHand{Ended: takeEndedFromMark(o.Dir)})
		}
		rl.desk.begin()
	}
	if o.Log != nil {
		rl.log = o.Log.Printf
	}
	go endWhenIdle(ctx, s, rl.lid.bridges, o.IdleEnd, cancel)
	if rl.desk != nil {
		go rl.desk.watchShells(ctx)
	}
	if s.Log != nil {
		s.Log.Printf("bento's helper serving on %s", l.Addr())
	}
	return s.Serve(ctx, l)
}

func endWhenIdle(ctx context.Context, s *remenvserver.Server, bridges func() bool, idle time.Duration, end func()) {
	every := min(idle/4, time.Second)
	tick := time.NewTicker(every)
	defer tick.Stop()
	var since time.Time
	said := [2]int{-1, -1}
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tick.C:
			if now := [2]int{s.Keeps(), s.Clients()}; now != said && s.Log != nil {
				s.Log.Printf("keeps %d terminals, %d connections open", now[0], now[1])
				said = now
			}
			if s.Clients() > 0 || s.Keeps() > 0 || s.IsRetired() || bridges() {
				since = time.Time{}
				continue
			}
			if since.IsZero() {
				since = now
			}
			if now.Sub(since) >= idle {
				if s.Log != nil {
					s.Log.Printf("nothing kept and no app connected for %s: ending", idle)
				}
				end()
				return
			}
		}
	}
}

type Link struct {
	Dir       string
	Program   string
	Args      []string
	Client    string
	Build     string
	Installed bool
}

var _ helper.Link = Link{}

func (l Link) dial(ctx context.Context) (net.Conn, error) {
	p := SocketPath(l.Dir)
	if err := ownedAlone(l.Dir, true); err != nil {
		return nil, err
	}
	if err := ownedAlone(p, false); err != nil {
		return nil, err
	}
	var d net.Dialer
	c, err := d.DialContext(ctx, "unix", p)
	if err != nil {
		return nil, err
	}
	uc, ok := c.(*net.UnixConn)
	if !ok {
		_ = c.Close()
		return nil, fmt.Errorf("%w: %s isn't a socket", helper.ErrNotOwn, p)
	}
	uid, err := remenvserver.PeerUID(uc)
	if err != nil {
		_ = c.Close()
		return nil, fmt.Errorf("%w: who answers on %s couldn't be read: %v", helper.ErrNotOwn, p, err)
	}
	if uid != os.Getuid() {
		_ = c.Close()
		return nil, fmt.Errorf("%w: a program of another account of this Mac (uid %d) answers on %s", helper.ErrNotOwn, uid, p)
	}
	return c, nil
}

func ownedAlone(p string, dir bool) error {
	info, err := os.Lstat(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("%w: %s couldn't be read: %v", helper.ErrNotOwn, p, err)
	}
	switch {
	case info.Mode()&os.ModeSymlink != 0:
		return fmt.Errorf("%w: %s is a symlink", helper.ErrNotOwn, p)
	case dir && !info.IsDir():
		return fmt.Errorf("%w: %s isn't a folder", helper.ErrNotOwn, p)
	case !dir && info.Mode()&os.ModeSocket == 0:
		return fmt.Errorf("%w: %s isn't a socket", helper.ErrNotOwn, p)
	}
	if st, ok := info.Sys().(*syscall.Stat_t); !ok || int(st.Uid) != os.Getuid() {
		return fmt.Errorf("%w: %s belongs to another account of this Mac", helper.ErrNotOwn, p)
	}
	if perm := info.Mode().Perm(); perm&0o077 != 0 {
		return fmt.Errorf("%w: %s is open to other accounts of this Mac (mode %04o); remove it, or make it yours alone (chmod 700)", helper.ErrNotOwn, p, perm)
	}
	return nil
}

func (l Link) Connect(ctx context.Context) (remenv.API, error) {
	if err := l.ensure(ctx); err != nil {
		return nil, err
	}
	return sshremenv.ServerAPI("Bento's daemon", l.dial, remenvapi.Revision, l.Client)
}

func (l Link) Dial(ctx context.Context) (remenv.API, error) {
	c, err := l.dial(ctx)
	if errors.Is(err, helper.ErrNotOwn) {
		return nil, fmt.Errorf("%w: %w", helper.ErrNotRunning, err)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %v", helper.ErrNotRunning, err)
	}
	_ = c.Close()
	return sshremenv.ServerAPI("Bento's daemon", l.dial, remenvapi.Revision, l.Client)
}

func (l Link) AttachTerminal(ctx context.Context, id string, foreground func(remenv.Front)) (remenv.TermStream, error) {
	c, err := l.dial(ctx)
	if err != nil {
		return nil, err
	}
	s, err := sshremenv.AttachTerminalOn(ctx, c, id, foreground)
	if err != nil && ctx.Err() != nil {
		return nil, l.noAnswer(err)
	}
	return s, err
}

func (l Link) noAnswer(err error) error {
	return fmt.Errorf("%w on %s: %w", helper.ErrNoAnswer, SocketPath(l.Dir), err)
}

func (l Link) ensure(ctx context.Context) error {
	c, err := l.dial(ctx)
	if err == nil {
		return c.Close()
	}
	if errors.Is(err, helper.ErrNotOwn) {
		return err
	}
	if l.Program == "" {
		return errors.New("Bento's daemon isn't running and this Bento can't start one")
	}
	if err := os.MkdirAll(l.Dir, 0o700); err != nil {
		return err
	}
	unlock, err := lockFile(filepath.Join(l.Dir, startLock))
	if err != nil {
		return err
	}
	defer unlock()
	if c, err := l.dial(ctx); err == nil {
		return c.Close()
	} else if errors.Is(err, helper.ErrNotOwn) {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if liveTaken(l.Dir) {
		return l.waitLive(ctx)
	}
	ended, err := l.start()
	if err != nil {
		return err
	}
	var last error
	limit := time.After(startWait)
	for {
		c, err := l.dial(ctx)
		if err == nil {
			return c.Close()
		}
		if errors.Is(err, helper.ErrNotOwn) {
			return err
		}
		last = err
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ended:
			if c, err := l.dial(ctx); err == nil {
				return c.Close()
			}
			return fmt.Errorf("Bento's daemon ended as it started (its log: %s): %w", filepath.Join(l.Dir, LogName), last)
		case <-limit:
			return fmt.Errorf("Bento's daemon didn't answer on %s: %w", SocketPath(l.Dir), last)
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func (l Link) waitLive(ctx context.Context) error {
	limit := time.After(liveWait)
	for {
		c, err := l.dial(ctx)
		if err == nil {
			return c.Close()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-limit:
			return fmt.Errorf("%w on %s: %v", helper.ErrNoAnswer, SocketPath(l.Dir), err)
		case <-time.After(100 * time.Millisecond):
		}
	}
}

const startWait = time.Minute

var liveWait = 10 * time.Second

func (l Link) start() (ended <-chan struct{}, err error) {
	logf, err := os.OpenFile(filepath.Join(l.Dir, LogName), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	defer logf.Close()
	null, err := os.Open(os.DevNull)
	if err != nil {
		return nil, err
	}
	defer null.Close()
	c := exec.Command(l.Program, l.Args...)
	c.Dir = l.Dir
	c.Stdin, c.Stdout, c.Stderr = null, logf, logf
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := c.Start(); err != nil {
		return nil, fmt.Errorf("starting Bento's daemon: %w", err)
	}
	done := make(chan struct{})
	crash.Go("machelper: reaping the helper", func() {
		_ = c.Wait()
		close(done)
	})
	return done, nil
}

func lockFile(p string) (func(), error) {
	f, err := os.OpenFile(p, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		_ = f.Close()
		return nil, err
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, nil
}
