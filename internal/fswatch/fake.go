package fswatch

import (
	"slices"
	"sync"
)

type Fake struct {
	out chan []Event

	mu     sync.Mutex
	roots  []string
	closed bool
}

func NewFake() *Fake {
	return &Fake{out: make(chan []Event, 64)}
}

func (f *Fake) Emit(events ...Event) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return
	}
	f.out <- slices.Clone(events)
}

func (f *Fake) Events() <-chan []Event { return f.out }

func (f *Fake) SetRoots(roots []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return ErrClosed
	}
	f.roots = slices.Clone(roots)
	return nil
}

func (f *Fake) Roots() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.roots)
}

func (f *Fake) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.closed {
		f.closed = true
		close(f.out)
	}
	return nil
}
