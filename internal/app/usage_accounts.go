package app

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/secrets"
	"github.com/ThreeDotsLabs/bento/internal/usage"
)

const UsageRefusedRetry = time.Hour

type accountPolls struct {
	next     map[core.ID]time.Time
	failures map[core.ID]int
	inflight bool

	mu      sync.Mutex
	results []accountUsageResult
}

type accountUsageResult struct {
	account core.ID
	snap    core.UsageSnapshot
	err     error
	noToken bool
}

func (a *App) usageAccounts() []core.Account {
	var out []core.Account
	for _, acc := range slices.Concat(a.State.MacAccounts(core.AgentClaude), a.State.ProjectAccounts(core.AgentClaude)) {
		if acc.ID != core.TerminalAccountID(core.AgentClaude) && acc.Kind == core.AccountPlan {
			out = append(out, acc)
		}
	}
	slices.SortFunc(out, func(x, y core.Account) int { return cmp.Compare(x.ID, y.ID) })
	return out
}

func (a *App) tickAccountUsage(now time.Time) {
	if a.AccountUsage == nil {
		return
	}
	p := &a.accountUsage
	a.drainAccountUsage(now)
	if p.inflight {
		return
	}
	if !a.claudeUsed() {
		clear(p.next)
		return
	}
	accounts := a.usageAccounts()
	for id := range p.next {
		if !slices.ContainsFunc(accounts, func(acc core.Account) bool { return acc.ID == id }) {
			delete(p.next, id)
			delete(p.failures, id)
		}
	}
	if a.usageWaitsForOutside() {
		return
	}
	for _, acc := range accounts {
		if p.inflight {
			return
		}
		if now.Before(p.next[acc.ID]) {
			continue
		}
		a.fetchAccountUsage(acc)
		a.drainAccountUsage(now)
	}
}

func (a *App) fetchAccountUsage(acc core.Account) {
	p := &a.accountUsage
	p.inflight = true
	src, run := a.AccountUsage, a.Background
	if run == nil {
		run = func(f func()) { go f() }
	}
	run(func() {
		r := accountUsageResult{account: acc.ID}
		if token, ok := a.usageToken(acc); ok {
			ctx, cancel := context.WithTimeout(context.Background(), UsageTimeout)
			r.snap, r.err = src.FetchAs(ctx, usage.Credentials{AccessToken: token.Reveal()})
			cancel()
		} else {
			r.noToken = true
		}
		p.mu.Lock()
		p.results = append(p.results, r)
		p.mu.Unlock()
		if a.OnOutput != nil {
			a.OnOutput()
		}
	})
}

func (a *App) drainAccountUsage(now time.Time) {
	p := &a.accountUsage
	p.mu.Lock()
	results := p.results
	p.results = nil
	p.mu.Unlock()
	if p.next == nil {
		p.next, p.failures = map[core.ID]time.Time{}, map[core.ID]int{}
	}
	for _, r := range results {
		p.inflight = false
		id := r.account
		var rl *usage.RateLimited
		switch {
		case r.noToken:
			p.next[id] = now.Add(UsagePoll)
		case r.err == nil:
			p.failures[id] = 0
			p.next[id] = now.Add(UsagePoll)
			a.apply(now, core.ReportAccountUsage{AccountID: id, Limits: r.snap.Limits, Breakdown: r.snap.Breakdown, FromEndpoint: true, At: now})
		case errors.As(r.err, &rl):
			p.next[id] = rl.RetryAfter
		case errors.Is(r.err, usage.ErrUnauthorized) || errors.Is(r.err, usage.ErrForbidden):
			p.next[id] = now.Add(UsageRefusedRetry)
		default:
			p.failures[id]++
			p.next[id] = now.Add(min(UsageRetry<<(p.failures[id]-1), UsageRetryMax))
		}
	}
}

func (a *App) accountUsageWake() (time.Time, bool) {
	p := &a.accountUsage
	var t time.Time
	if a.AccountUsage == nil || p.inflight {
		return t, false
	}
	for _, at := range p.next {
		if t.IsZero() || at.Before(t) {
			t = at
		}
	}
	return t, !t.IsZero()
}

func (a *App) usageToken(acc core.Account) (secrets.Value, bool) {
	now := a.clock()
	a.keys.mu.Lock()
	e, kept := a.keys.cache[acc.ID]
	a.keys.mu.Unlock()
	if kept && now.Before(e.until) && !e.value.Empty() {
		return e.value, true
	}
	if acc.Project() || acc.Way != core.WayBrowser && acc.Way != core.WayPaste {
		return secrets.Value{}, false
	}
	h, ok := a.heldSignInOf(acc.ID)
	if !ok || h.AccessToken == "" {
		return secrets.Value{}, false
	}
	if exp := h.expires(); !exp.IsZero() && !now.Before(exp) {
		return secrets.Value{}, false
	}
	return secrets.NewValue(h.AccessToken), true
}
