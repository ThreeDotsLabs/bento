package remenvserver

import (
	"net"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

var retireReplyWait = 200 * time.Millisecond

func (s *Server) retire(h *handing, successor int) {
	h.end()
	for _, fd := range h.fds {
		_ = unix.Close(fd)
	}
	h.fds = nil
	s.closeHandedTerminals()
	s.mu.Lock()
	s.retiredTo = successor
	l, g := s.listener, s.grpc
	s.mu.Unlock()
	s.Log.Printf("handed over to process %d, which serves in this one's place: this one retires", successor)
	if ul, ok := l.(*net.UnixListener); ok {
		ul.SetUnlinkOnClose(false)
	}
	go func() {
		time.Sleep(retireReplyWait)
		if l != nil {
			_ = l.Close()
		}
		if g != nil {
			g.Stop()
		}
		if s.Retired != nil {
			s.Retired(s.ownChildren(), filepath.Join(s.stateDir(), ExitsDirName))
		}
	}()
}

func (s *Server) closeHandedTerminals() {
	ts := s.terms()
	ts.mu.Lock()
	defer ts.mu.Unlock()
	for _, t := range ts.m {
		t.mu.Lock()
		if t.tty != nil {
			_ = t.tty.Close()
		}
		if t.pty != nil {
			_ = t.pty.Close()
		}
		t.mu.Unlock()
	}
}

func (s *Server) IsRetired() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.retiredTo != 0
}

func (s *Server) ownChildren() map[int]string {
	out := map[int]string{}
	ts := s.terms()
	ts.mu.Lock()
	defer ts.mu.Unlock()
	for _, t := range ts.m {
		if ended, _ := t.exited(); ended || t.proc == nil || t.reapedElsewhere {
			continue
		}
		out[t.proc.Pid] = t.id
	}
	return out
}
