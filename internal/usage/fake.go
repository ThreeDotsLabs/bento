package usage

import (
	"context"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type Fake struct {
	mu    sync.Mutex
	snap  core.UsageSnapshot
	err   error
	calls int
}

func (f *Fake) Set(snap core.UsageSnapshot, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.snap, f.err = snap, err
}

func (f *Fake) Calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func (f *Fake) Fetch(context.Context) (core.UsageSnapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	return f.snap, f.err
}
