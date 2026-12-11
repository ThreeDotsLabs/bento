package remenvserver

import (
	"errors"
	"maps"
	"net"
	"slices"
	"sync"
	"time"

	"golang.org/x/sys/unix"

	"github.com/ThreeDotsLabs/bento/internal/procargs"
	"github.com/ThreeDotsLabs/bento/internal/ptymode"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

var errHelperNoDocker = errors.New("Bento's daemon on a Mac runs no docker")

func (s *Server) stateDir() string {
	if s.Dir != "" {
		return s.Dir
	}
	return StateDir(s.Home)
}

func ListenAt(p string) (net.Listener, error) {
	l, err := listenFile(p)
	if err != nil {
		return nil, err
	}
	return newPeerListener(l), nil
}

func (s *Server) Clients() int { return int(s.clients.Load()) }

func (s *Server) Keeps() int {
	ts := s.terms()
	ts.mu.Lock()
	defer ts.mu.Unlock()
	n := 0
	for _, t := range ts.m {
		if ended, _ := t.exited(); !ended {
			n++
		}
	}
	return n
}

func (s *Server) counted(c net.Conn) net.Conn {
	s.clients.Add(1)
	return &countedConn{Conn: c, done: func() { s.clients.Add(-1) }}
}

type countedConn struct {
	net.Conn
	once sync.Once
	done func()
}

func (c *countedConn) Close() error {
	c.once.Do(c.done)
	return c.Conn.Close()
}

const foregroundEvery = 250 * time.Millisecond

func (t *terminal) tellForeground(stop <-chan struct{}, write func(*remenvv1.ServerFrame) error) {
	tick := time.NewTicker(foregroundEvery)
	defer tick.Stop()
	var said []string
	saidPID, saidCwd := 0, ""
	var saidPassword *bool
	first := true
	program := 0
	if t.proc != nil {
		program = t.proc.Pid
	}
	for {
		argv, pid := t.foreground()
		cwd := programDir(program)
		password := t.passwordPrompt()
		if first || pid != saidPID || cwd != saidCwd || !slices.Equal(argv, said) || !samePassword(password, saidPassword) {
			if write(&remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_Foreground{Foreground: &remenvv1.Foreground{Argv: argv, Pid: int32(pid), ProgramPid: int32(program), Cwd: cwd, PasswordPrompt: password}}}) != nil {
				return
			}
			said, saidPID, saidCwd, saidPassword, first = argv, pid, cwd, password, false
		}
		select {
		case <-stop:
			return
		case <-t.done:
			return
		case <-tick.C:
		}
	}
}

func (t *terminal) passwordPrompt() *bool {
	if t.proc == nil {
		return nil
	}
	on, known := ptymode.PasswordPrompt(t.pty)
	if !known {
		return nil
	}
	return &on
}

func samePassword(a, b *bool) bool {
	return (a == nil) == (b == nil) && (a == nil || *a == *b)
}

func programDir(pid int) string {
	if pid <= 0 {
		return ""
	}
	dir, err := procargs.Dir(pid)
	if err != nil {
		return ""
	}
	return dir
}

func (t *terminal) foreground() ([]string, int) {
	if t.proc == nil || t.pty == nil {
		return nil, 0
	}
	conn, err := t.pty.SyscallConn()
	if err != nil {
		return nil, 0
	}
	pgrp := 0
	var ioErr error
	if err := conn.Control(func(fd uintptr) { pgrp, ioErr = unix.IoctlGetInt(int(fd), unix.TIOCGPGRP) }); err != nil || ioErr != nil {
		return nil, 0
	}
	if pgrp <= 0 || pgrp == t.proc.Pid {
		return nil, 0
	}
	argv, err := procargs.Of(pgrp)
	if err != nil || len(argv) == 0 {
		return nil, 0
	}
	return argv, pgrp
}

func (s *Server) Fronts() map[string]int {
	ts := s.terms()
	ts.mu.Lock()
	all := maps.Clone(ts.m)
	ts.mu.Unlock()
	out := map[string]int{}
	for id, t := range all {
		if ended, _ := t.exited(); ended {
			continue
		}
		if _, pgrp := t.foreground(); pgrp > 0 {
			out[id] = pgrp
		}
	}
	return out
}

func (s *Server) Looks() map[string]int {
	ts := s.terms()
	ts.mu.Lock()
	all := maps.Clone(ts.m)
	ts.mu.Unlock()
	out := map[string]int{}
	for id, t := range all {
		if ended, _ := t.exited(); ended {
			continue
		}
		_, pgrp := t.foreground()
		out[id] = pgrp
	}
	return out
}

const maxAppKept = 4 << 10

func (s *Server) AppKept() map[string][]byte {
	ts := s.terms()
	ts.mu.Lock()
	all := maps.Clone(ts.m)
	ts.mu.Unlock()
	out := map[string][]byte{}
	for id, t := range all {
		if ended, _ := t.exited(); ended {
			continue
		}
		t.mu.Lock()
		if len(t.appKept) > 0 {
			out[id] = slices.Clone(t.appKept)
		}
		t.mu.Unlock()
	}
	return out
}

func (s *Server) TerminalDone(id string) <-chan struct{} {
	t, ok := s.terminal(id)
	if !ok {
		c := make(chan struct{})
		close(c)
		return c
	}
	return t.done
}
