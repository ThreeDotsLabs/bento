package opqueue

import (
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/crash"
)

type Op[E, R any] struct {
	out      chan E
	wake     chan struct{}
	finished chan struct{}
	closed   chan struct{}

	mu    sync.Mutex
	queue []E
	done  bool
	drop  bool

	res R
	err error
}

func New[E, R any]() *Op[E, R] {
	o := &Op[E, R]{
		out:      make(chan E),
		wake:     make(chan struct{}, 1),
		finished: make(chan struct{}),
		closed:   make(chan struct{}),
	}
	crash.Go("git: events", o.pump)
	return o
}

func Done[E, R any](res R, err error) *Op[E, R] {
	o := New[E, R]()
	o.Finish(res, err)
	return o
}

func (o *Op[E, R]) Events() <-chan E { return o.out }

func (o *Op[E, R]) Wait() (R, error) {
	<-o.finished
	o.mu.Lock()
	o.drop = true
	o.mu.Unlock()
	o.signal()
	<-o.closed
	return o.res, o.err
}

func (o *Op[E, R]) Emit(e E) {
	o.mu.Lock()
	if !o.done {
		o.queue = append(o.queue, e)
	}
	o.mu.Unlock()
	o.signal()
}

func (o *Op[E, R]) Finish(res R, err error) {
	o.res, o.err = res, err
	o.mu.Lock()
	o.done = true
	o.mu.Unlock()
	close(o.finished)
	o.signal()
}

func (o *Op[E, R]) signal() {
	select {
	case o.wake <- struct{}{}:
	default:
	}
}

func (o *Op[E, R]) pump() {
	defer close(o.closed)
	defer close(o.out)
	for {
		o.mu.Lock()
		if o.drop || (o.done && len(o.queue) == 0) {
			o.mu.Unlock()
			return
		}
		if len(o.queue) == 0 {
			o.mu.Unlock()
			<-o.wake
			continue
		}
		e := o.queue[0]
		o.mu.Unlock()
		select {
		case o.out <- e:
			o.mu.Lock()
			var zero E
			o.queue[0] = zero
			o.queue = o.queue[1:]
			o.mu.Unlock()
		case <-o.wake:
		}
	}
}
