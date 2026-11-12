package app

import (
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type busySet struct {
	mu     sync.Mutex
	n      map[string]int
	failed map[string]bool
	reason map[string]string
}

func (a *App) Busy(key string) bool {
	a.busy.mu.Lock()
	defer a.busy.mu.Unlock()
	return a.busy.n[key] > 0
}

func (a *App) Failed(key string) bool {
	a.busy.mu.Lock()
	defer a.busy.mu.Unlock()
	return a.busy.failed[key]
}

func (a *App) Reason(key string) string {
	a.busy.mu.Lock()
	defer a.busy.mu.Unlock()
	return a.busy.reason[key]
}

func (a *App) refuse(c core.Command, reason string) {
	a.busy.mu.Lock()
	defer a.busy.mu.Unlock()
	if a.busy.failed == nil {
		a.busy.failed = map[string]bool{}
	}
	if a.busy.reason == nil {
		a.busy.reason = map[string]string{}
	}
	for _, k := range core.BusyKeys(c) {
		a.busy.failed[k], a.busy.reason[k] = true, reason
	}
}

func (a *App) startBusy(c core.Command) (done func(failed bool)) {
	keys := core.BusyKeys(c)
	a.busy.mu.Lock()
	if a.busy.n == nil {
		a.busy.n = map[string]int{}
	}
	if a.busy.failed == nil {
		a.busy.failed = map[string]bool{}
	}
	for _, k := range keys {
		a.busy.n[k]++
		delete(a.busy.failed, k)
		delete(a.busy.reason, k)
	}
	a.busy.mu.Unlock()
	var once sync.Once
	return func(failed bool) {
		once.Do(func() {
			a.busy.mu.Lock()
			defer a.busy.mu.Unlock()
			for _, k := range keys {
				if a.busy.n[k]--; a.busy.n[k] <= 0 {
					delete(a.busy.n, k)
				}
				if failed {
					a.busy.failed[k] = true
				}
			}
		})
	}
}
