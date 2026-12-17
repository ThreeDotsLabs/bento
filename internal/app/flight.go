package app

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/crash"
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
	stay    int
	cancel  context.CancelFunc
	tags    map[string]int
}

type flightTagKey struct{}

func withFlightTag(ctx context.Context, tag string) context.Context {
	return context.WithValue(ctx, flightTagKey{}, tag)
}

func (f *flight) abandon(tag string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	seen := map[string]bool{tag: true}
	var others []string
	for key, c := range f.calls {
		if c.tags[tag] == 0 {
			continue
		}
		for t, n := range c.tags {
			if n > 0 && !seen[t] {
				seen[t] = true
				others = append(others, t)
			}
		}
		if c.cancel != nil {
			c.cancel()
		}
		delete(f.calls, key)
	}
	slices.Sort(others)
	return others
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

func (f *flight) busy(key string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.calls[key]
	return ok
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

func (f *flight) doCtx(ctx context.Context, key string, fn func(context.Context) (any, error)) (any, error) {
	tag, _ := ctx.Value(flightTagKey{}).(string)
	f.mu.Lock()
	c, ok := f.calls[key]
	if ok {
		c.waiters++
		c.stay++
	} else {
		c = &flightCall{done: make(chan struct{}), stay: 1}
		var work context.Context
		work, c.cancel = context.WithCancel(context.WithoutCancel(ctx))
		if f.calls == nil {
			f.calls = map[string]*flightCall{}
		}
		f.calls[key] = c
		crash.Go("doing "+key, func() {
			defer c.cancel()
			var val any
			var err error
			if !crash.Guard("doing "+key, func() { val, err = fn(work) }) {
				err = fmt.Errorf("bento panicked doing %s", key)
			}
			c.val, c.err = val, err
			f.end(key, c)
		})
	}
	if tag != "" {
		if c.tags == nil {
			c.tags = map[string]int{}
		}
		c.tags[tag]++
	}
	f.mu.Unlock()
	select {
	case <-c.done:
		return c.val, c.err
	case <-ctx.Done():
		f.mu.Lock()
		if tag != "" {
			c.tags[tag]--
		}
		c.stay--
		if c.stay == 0 {
			c.cancel()
			if f.calls[key] == c {
				delete(f.calls, key)
			}
		}
		f.mu.Unlock()
		return nil, ctx.Err()
	}
}

func onceCtx[T any](ctx context.Context, f *flight, key string, fn func(context.Context) (T, error)) (T, error) {
	v, err := f.doCtx(ctx, key, func(ctx context.Context) (any, error) { return fn(ctx) })
	t, _ := v.(T)
	return t, err
}

func once[T any](f *flight, key string, fn func() (T, error)) (T, error) {
	v, err := f.do(key, func() (any, error) { return fn() })
	t, _ := v.(T)
	return t, err
}

func engineKey(eng interface{ Endpoint() string }, key string) string {
	return eng.Endpoint() + "|" + key
}
