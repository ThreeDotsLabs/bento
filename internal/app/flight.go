package app

import (
	"fmt"
	"sync"
)

type flight struct {
	mu    sync.Mutex
	calls map[string]*flightCall
}

type flightCall struct {
	done    chan struct{}
	val     any
	err     error
	waiters int
}

func (f *flight) do(key string, fn func() (any, error)) (val any, err error) {
	f.mu.Lock()
	if c, ok := f.calls[key]; ok {
		c.waiters++
		f.mu.Unlock()
		<-c.done
		return c.val, c.err
	}
	c := &flightCall{done: make(chan struct{})}
	if f.calls == nil {
		f.calls = map[string]*flightCall{}
	}
	f.calls[key] = c
	f.mu.Unlock()
	defer func() {
		c.val, c.err = val, err
		if r := recover(); r != nil {
			c.err = fmt.Errorf("bento panicked doing %s: %v", key, r)
			f.end(key, c)
			panic(r)
		}
		f.end(key, c)
	}()
	return fn()
}

func (f *flight) end(key string, c *flightCall) {
	f.mu.Lock()
	if f.calls[key] == c {
		delete(f.calls, key)
	}
	f.mu.Unlock()
	close(c.done)
}

func (f *flight) waiting(key string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	if c, ok := f.calls[key]; ok {
		return c.waiters
	}
	return 0
}

func once[T any](f *flight, key string, fn func() (T, error)) (T, error) {
	v, err := f.do(key, func() (any, error) { return fn() })
	t, _ := v.(T)
	return t, err
}
