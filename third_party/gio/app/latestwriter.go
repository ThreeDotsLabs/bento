// SPDX-License-Identifier: Unlicense OR MIT

package app

import "sync"

// latestWriter writes text behind its caller, on one goroutine: a text
// overtaken before its turn is never written, the newest always is.
// The Mac's pasteboard answers through its server, which a busy Mac
// keeps waiting for seconds, and its caller is the main thread.
type latestWriter struct {
	write func(string)

	mu   sync.Mutex
	next *string
	busy bool
	idle *sync.Cond
}

func newLatestWriter(write func(string)) *latestWriter {
	lw := &latestWriter{write: write}
	lw.idle = sync.NewCond(&lw.mu)
	return lw
}

// Write hands s to the writer and returns.
func (lw *latestWriter) Write(s string) {
	lw.mu.Lock()
	defer lw.mu.Unlock()
	lw.next = &s
	if !lw.busy {
		lw.busy = true
		go lw.run()
	}
}

func (lw *latestWriter) run() {
	for {
		lw.mu.Lock()
		s := lw.next
		lw.next = nil
		if s == nil {
			lw.busy = false
			lw.idle.Broadcast()
			lw.mu.Unlock()
			return
		}
		lw.mu.Unlock()
		lw.write(*s)
	}
}

// Wait returns once every text handed before is written: a read of
// what was just copied reads it.
func (lw *latestWriter) Wait() {
	lw.mu.Lock()
	defer lw.mu.Unlock()
	for lw.busy {
		lw.idle.Wait()
	}
}
