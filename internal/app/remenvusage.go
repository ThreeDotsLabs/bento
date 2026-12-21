package app

import (
	"context"
	"math"
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

func (a *App) watchUsage(h core.RemEnv) {
	a.remEnvWatch("usage", h, func(ctx context.Context) {
		api, release, err := a.remEnvAPI(h)
		if err != nil {
			return
		}
		defer release()
		hello, err := api.Hello(ctx)
		if err != nil || !slices.Contains(hello.Capabilities, remenvv1.Accounts_WatchUsage_FullMethodName) {
			return
		}
		_ = api.WatchUsage(ctx, func(r remenv.UsageReport) {
			counted := make(chan bool, 1)
			a.post(func() { counted <- a.countRemEnvReport(h.ID, r) })
			select {
			case <-counted:
			case <-ctx.Done():
				return
			}
			tctx, tcancel := context.WithTimeout(ctx, 30*time.Second)
			_ = api.TakeUsage(tctx, r.Seq)
			tcancel()
		})
	})
}

func (a *App) countRemEnvReport(remEnv core.ID, r remenv.UsageReport) bool {
	if r.Lost > 0 {
		a.apply(a.now(), core.NoteRemEnvUsageLost{ID: remEnv, Lost: r.Lost})
	}
	pane := a.remEnvPaneOfTerm(remEnv, r.TerminalID)
	counted := a.countReport(pane, remEnv, r)
	if counted {
		a.planReported(pane, r)
	}
	return counted
}

func (a *App) planReported(pane core.ID, r remenv.UsageReport) {
	switch {
	case r.Refused:
		a.readPaneSignIn(pane, core.SignInAfterRefusal, false)
	case r.Org != "":
		a.planAnswered(pane, r.Org)
	}
}

func (a *App) countReport(pane, from core.ID, r remenv.UsageReport) bool {
	if r.Hold != remenv.HoldNone {
		return a.sayServerHold(pane, r)
	}
	if remenv.CheckUsageReport(r) != nil || pane == "" {
		return false
	}
	accs := a.paneReportAccounts(pane)
	if len(accs) == 0 || remEnvOpencodeOwnKey(r.Account) {
		return false
	}
	acc := accs[0]
	if i := slices.IndexFunc(accs, func(id core.ID) bool { return remEnvKeyID(id) == r.Account }); i >= 0 {
		acc = accs[i]
	}
	if windows := remenv.SoundWindows(r, a.now()); len(windows) > 0 && (from == "" || r.Account == remEnvKeyID(acc)) {
		limits := make([]core.UsageLimit, 0, len(windows))
		for _, l := range windows {
			limits = append(limits, core.UsageLimit{Kind: l.Kind, Scope: l.Scope, Percent: l.Percent, ResetsAt: l.ResetsAt})
		}
		at := a.now()
		if !r.At.IsZero() && r.At.Before(at) {
			at = r.At
		}
		a.apply(a.now(), core.ReportAccountUsage{AccountID: acc, Limits: limits, At: at})
	}
	add := core.APIDay{Requests: 1, Input: r.Input, Output: r.Output, CacheRead: r.CacheRead, CacheWrite: r.CacheWrite, Cost: r.Cost}
	if from != "" {
		add.RemEnvs = []core.ID{from}
	}
	if r.Failed {
		add.Failed = 1
	}
	if r.Answers > 0 {
		add.Requests, add.Failed = int64(r.Answers), int64(r.FailedAnswers)
	}
	a.countRequest(acc, pane, remenv.Line(r.Model, 128), add, r.Unread)
	return true
}

func (a *App) paneReportAccounts(pane core.ID) []core.ID {
	if _, own := a.State.OwnSignIn(pane); own {
		return nil
	}
	var out []core.ID
	if acc, ok := a.State.PaneAccount(pane); ok {
		out = append(out, acc.ID)
	}
	if kind, _ := a.remEnvRanKindRead(pane); kind.Name() == string(core.AgentOpencode) {
		for _, p := range core.Providers {
			if acc, _, ok := a.State.ProviderAccountFor(pane, p); ok && !slices.Contains(out, acc.ID) {
				out = append(out, acc.ID)
			}
		}
	}
	return out
}

func (a *App) remEnvPaneOfTerm(remEnv core.ID, term string) core.ID {
	for _, sp := range a.State.Spaces {
		for _, wt := range sp.Worktrees {
			if wt.RemEnv != remEnv {
				continue
			}
			for _, t := range wt.Tabs {
				for _, p := range t.Panes {
					if p.RemEnvTerm == term && term != "" {
						return p.ID
					}
				}
			}
		}
	}
	return ""
}

func (a *App) sendAllowances() {
	st := a.remEnvsState()
	type send struct {
		remEnv core.RemEnv
		al     remenv.Allowance
		pane   core.ID
	}
	var out []send
	for _, sp := range a.State.Spaces {
		for _, wt := range sp.Worktrees {
			h, ok := a.State.RemEnv(wt.RemEnv)
			if !ok || wt.RemEnv == "" || h.Revision < core.RemEnvUsageSince {
				continue
			}
			for _, t := range wt.Tabs {
				for _, p := range t.Panes {
					ag, ok := a.State.AgentForPane(p.ID)
					if p.RemEnvTerm == "" || p.JoinedFrom != "" || !ok {
						continue
					}
					c := a.State.RemEnvAllowance(ag.ID, a.now())
					al := remenv.Allowance{TerminalID: p.RemEnvTerm, Held: c.Held, Sentence: c.Sentence, Limitless: c.Limitless, Left: math.Round(c.Left), AtLimit: c.AtLimit, Ended: c.Ended}
					st.mu.Lock()
					was, sent := st.allowSent[p.ID]
					st.mu.Unlock()
					if sent && was == al {
						continue
					}
					out = append(out, send{h, al, p.ID})
				}
			}
		}
	}
	for _, s := range out {
		s := s
		a.background(func() {
			api, release, err := a.remEnvAPI(s.remEnv)
			if err != nil {
				return
			}
			defer release()
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if api.SetAllowance(ctx, s.al) == nil {
				st.mu.Lock()
				if st.allowSent == nil {
					st.allowSent = map[core.ID]remenv.Allowance{}
				}
				st.allowSent[s.pane] = s.al
				st.mu.Unlock()
			}
		})
	}
}

type remEnvWatchKey struct {
	kind   string
	remEnv core.ID
}

type remEnvWatching struct{ stop context.CancelFunc }

func (a *App) remEnvWatch(kind string, h core.RemEnv, watch func(ctx context.Context)) {
	st := a.remEnvsState()
	key := remEnvWatchKey{kind, h.ID}
	st.mu.Lock()
	if st.watches == nil {
		st.watches = map[remEnvWatchKey]*remEnvWatching{}
	}
	if st.watches[key] != nil || st.watchGone[h.ID] {
		st.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(a.closing)
	w := &remEnvWatching{stop: cancel}
	st.watches[key] = w
	st.mu.Unlock()
	a.background(func() {
		defer func() {
			cancel()
			st.mu.Lock()
			if st.watches[key] == w {
				delete(st.watches, key)
			}
			st.mu.Unlock()
		}()
		watch(ctx)
	})
}

func (a *App) stopRemEnvWatches(remEnv core.ID) {
	st := a.remEnvsState()
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.watchGone == nil {
		st.watchGone = map[core.ID]bool{}
	}
	st.watchGone[remEnv] = true
	for key, w := range st.watches {
		if key.remEnv == remEnv {
			w.stop()
		}
	}
}

func (a *App) sayServerHold(pane core.ID, r remenv.UsageReport) bool {
	if pane == "" {
		return false
	}
	now := a.clock()
	at := r.At
	if at.IsZero() || at.After(now) {
		at = now
	}
	var cmd core.Command
	switch r.Hold {
	case remenv.HoldWaits:
		cmd = core.HoldRequestWaits{PaneID: pane, At: at}
	case remenv.HoldBroke:
		cmd = core.HoldWaitBroke{PaneID: pane, At: at}
	case remenv.HoldRefused:
		cmd = core.HoldRequestRefused{PaneID: pane, At: at}
	default:
		return false
	}
	a.apply(now, cmd)
	return true
}
