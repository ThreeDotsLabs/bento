package term

import (
	"sync"

	"golang.org/x/sys/unix"
)

func (s *Session) ForegroundCommand() (argv []string, ok bool) {
	argv, _, ok = s.ForegroundProgram()
	return argv, ok
}

func (s *Session) ForegroundProgram() (argv []string, pid int, ok bool) {
	pgrp, ok := s.foregroundGroup()
	if !ok {
		return nil, 0, false
	}
	argv, err := s.fg.args(pgrp, processArgs)
	if err != nil || len(argv) == 0 {
		return nil, 0, false
	}
	return argv, pgrp, true
}

type foregroundMemo struct {
	mu   sync.Mutex
	pid  int
	name string
	argv []string
}

func (m *foregroundMemo) args(pid int, read func(int) ([]string, error)) ([]string, error) {
	name, err := processName(pid)
	if err != nil {
		return read(pid)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.argv != nil && m.pid == pid && m.name == name {
		return m.argv, nil
	}
	argv, err := read(pid)
	if err != nil {
		return nil, err
	}
	m.pid, m.name, m.argv = pid, name, argv
	return argv, nil
}

func (s *Session) ForegroundPiped() bool {
	pgrp, ok := s.foregroundGroup()
	if !ok {
		return false
	}
	parent := 0
	if s.foreground != nil {
		_, parent, _ = s.foreground()
	} else if p := s.process(); p != nil {
		parent = p.Pid
	}
	return parent > 0 && groupChildren(pgrp, parent) > 1
}

func (s *Session) foregroundGroup() (pgrp int, ok bool) {
	if s.foreground != nil {
		pgrp, _, ok := s.foreground()
		return pgrp, ok
	}
	p := s.process()
	if p == nil {
		return 0, false
	}
	conn, err := s.pty.SyscallConn()
	if err != nil {
		return 0, false
	}
	var ioctlErr error
	if err := conn.Control(func(fd uintptr) { pgrp, ioctlErr = unix.IoctlGetInt(int(fd), unix.TIOCGPGRP) }); err != nil || ioctlErr != nil {
		return 0, false
	}
	if pgrp <= 0 || pgrp == p.Pid {
		return 0, false
	}
	return pgrp, true
}
