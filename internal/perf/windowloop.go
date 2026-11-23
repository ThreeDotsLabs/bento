package perf

import "sync/atomic"

type LoopProbe interface {
	MainThread
	Waiting()
	Busy()
}

type WindowLoop struct {
	pinged   atomic.Uint64
	answered atomic.Uint64
	waiting  atomic.Bool
}

func (l *WindowLoop) Ping(seq uint64) {
	l.pinged.Store(seq)
	if l.waiting.Load() {
		l.answered.Store(seq)
	}
}

func (l *WindowLoop) Answered() uint64 {
	if l.waiting.Load() {
		l.answered.Store(l.pinged.Load())
	}
	return l.answered.Load()
}

func (l *WindowLoop) Waiting() {
	l.waiting.Store(true)
	l.answered.Store(l.pinged.Load())
}

func (l *WindowLoop) Busy() { l.waiting.Store(false) }
