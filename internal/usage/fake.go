package usage

import (
	"context"
	"slices"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type Fake struct {
	mu    sync.Mutex
	snap  core.UsageSnapshot
	err   error
	calls int
	as    map[string]fakeAnswer
	asked []string
}

type fakeAnswer struct {
	snap core.UsageSnapshot
	err  error
}

var (
	_ Source        = (*Fake)(nil)
	_ AccountSource = (*Fake)(nil)
)

func (f *Fake) Set(snap core.UsageSnapshot, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.snap, f.err = snap, err
}

func (f *Fake) SetFor(token string, snap core.UsageSnapshot, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.as == nil {
		f.as = map[string]fakeAnswer{}
	}
	f.as[token] = fakeAnswer{snap: snap, err: err}
}

func (f *Fake) Calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func (f *Fake) Asked() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.asked)
}

func (f *Fake) Fetch(context.Context) (core.UsageSnapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	return f.snap, f.err
}

func (f *Fake) FetchAs(_ context.Context, creds Credentials) (core.UsageSnapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, creds.AccessToken)
	if a, ok := f.as[creds.AccessToken]; ok {
		return a.snap, a.err
	}
	return f.snap, f.err
}
