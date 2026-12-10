package remenvserver

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/crash"
)

var handStall = 10 * time.Second

const StallLogName = "handover-stall.log"

var errHandStalled = errors.New("the hand-over stalled before its exec and was given up")

func (s *Server) execWithin(h *handing, program string, exec func() error) error {
	done := make(chan error, 1)
	crash.Go("handing the server over", func() {
		err := errors.New("the hand-over panicked")
		defer func() { done <- err }()
		err = exec()
	})
	stall := time.NewTimer(handStall)
	defer stall.Stop()
	select {
	case err := <-done:
		return err
	case <-stall.C:
	}
	path := filepath.Join(s.stateDir(), StallLogName)
	where := path
	if err := os.WriteFile(path, allStacks(), 0o600); err != nil {
		where = fmt.Sprintf("nowhere (%v)", err)
	}
	if h.giveUp() {
		s.Log.Printf("the hand-over to %s didn't reach its exec in %s: given up, every goroutine's stack is in %s", program, handStall, where)
	} else {
		s.Log.Printf("the hand-over to %s is in its exec after %s: every goroutine's stack is in %s", program, handStall, where)
	}
	return <-done
}

func (h *handing) execNow(exec func() error) error {
	h.execMu.Lock()
	defer h.execMu.Unlock()
	if h.gaveUp {
		return errHandStalled
	}
	return exec()
}

func (h *handing) giveUp() bool {
	if !h.execMu.TryLock() {
		return false
	}
	defer h.execMu.Unlock()
	h.gaveUp = true
	return true
}

func allStacks() []byte {
	buf := make([]byte, 1<<20)
	for {
		n := runtime.Stack(buf, true)
		if n < len(buf) || len(buf) >= 64<<20 {
			return buf[:n]
		}
		buf = make([]byte, 2*len(buf))
	}
}
