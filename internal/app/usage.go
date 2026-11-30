package app

import (
	"context"
	"errors"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/usage"
)

func (a *App) NextUsagePoll() (time.Time, bool) {
	return a.usage.next, a.Usage != nil && !a.usage.inflight
}

func (a *App) scheduleUsage(at time.Time) {
	if a.Usage == nil {
		return
	}
	if a.usage.next.IsZero() || at.Before(a.usage.next) {
		a.usage.next = at
	}
}

func (a *App) tickUsage(now time.Time) {
	if a.Usage == nil || !a.claudeUsed() {
		return
	}
	a.drainUsage(now)
	if a.usage.inflight || now.Before(a.usage.next) || a.usageWaitsForOutside() {
		return
	}
	a.usage.inflight = true
	src, run := a.Usage, a.Background
	if run == nil {
		run = func(f func()) { go f() }
	}
	run(func() {
		ctx, cancel := context.WithTimeout(context.Background(), UsageTimeout)
		defer cancel()
		snap, err := src.Fetch(ctx)
		a.usage.mu.Lock()
		a.usage.results = append(a.usage.results, usageResult{snap: snap, err: err})
		a.usage.mu.Unlock()
		if a.OnOutput != nil {
			a.OnOutput()
		}
	})
	a.drainUsage(now)
}

func (a *App) claudeUsed() bool {
	s := a.State
	if pick := s.NewSpaceAgentNow(); pick.Known() && s.AgentWordKind(pick.Word) == core.AgentClaude {
		return true
	}
	if s.ConciergeKind() == core.AgentClaude {
		return true
	}
	if f, _ := s.FoundAgentOf(string(core.AgentClaude)); f.Installed() {
		return true
	}
	for _, acc := range s.MacAccounts(core.AgentClaude) {
		if acc.ID != core.TerminalAccountID(core.AgentClaude) {
			return true
		}
	}
	return false
}

func (a *App) drainUsage(now time.Time) {
	a.usage.mu.Lock()
	results := a.usage.results
	a.usage.results = nil
	a.usage.mu.Unlock()
	for _, r := range results {
		a.usage.inflight = false
		if r.err != nil {
			a.usage.failures++
			var rl *usage.RateLimited
			if errors.As(r.err, &rl) {
				a.usage.next = rl.RetryAfter
			} else {
				a.usage.next = now.Add(min(UsageRetry<<(a.usage.failures-1), UsageRetryMax))
			}
			a.apply(now, core.UsageFetchFailed{Err: r.err.Error(), At: now})
			continue
		}
		a.usage.failures = 0
		a.usage.next = now.Add(UsagePoll)
		r.snap.At = now
		a.apply(now, core.ReportUsage{Snapshot: r.snap})
	}
}
