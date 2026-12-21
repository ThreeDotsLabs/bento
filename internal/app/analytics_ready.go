package app

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

type readyWaits map[core.ID]readyWait

type readyWait struct {
	actor  analytics.Actor
	began  time.Time
	silent bool
}

func (a *App) waitReady(now time.Time, p core.Pane, actor analytics.Actor, began time.Time) {
	switch {
	case p.Starting.Attach:
		a.Analytics.CountBy(actor, func(u *reportpb.Usage) { u.Agents.Started.How.Attached++ })
	case p.Starting.Resume:
		a.Analytics.CountBy(actor, func(u *reportpb.Usage) { u.Agents.Started.How.Resumed++ })
	default:
		a.Analytics.CountBy(actor, func(u *reportpb.Usage) { u.Agents.Started.How.NewConversation++ })
	}
	if a.readyWaits == nil {
		a.readyWaits = readyWaits{}
	}
	a.readyWaits[p.ID] = readyWait{actor: actor, began: began}
	if ag, ok := a.State.AgentForPane(p.ID); ok && ag.Ready {
		a.reportedIn(now, ag)
	}
}

func (a *App) reportedIn(now time.Time, ag core.Agent) {
	w, ok := a.readyWaits[ag.PaneID]
	if !ok {
		return
	}
	delete(a.readyWaits, ag.PaneID)
	if !ag.Ready && !w.silent && ag.Silent(now) {
		a.Analytics.CountBy(w.actor, func(u *reportpb.Usage) { u.Agents.Silent++ })
	}
	a.Analytics.CountBy(w.actor, func(u *reportpb.Usage) { u.Agents.Ready++ })
	a.Analytics.Took(now.Sub(w.began), func(t *reportpb.Timings) *reportpb.Spread { return t.AgentReady })
}

func (a *App) tickReady(now time.Time) {
	for id, w := range a.readyWaits {
		ag, ok := a.State.AgentForPane(id)
		if !ok {
			delete(a.readyWaits, id)
			continue
		}
		if w.silent || !ag.Silent(now) {
			continue
		}
		w.silent = true
		a.readyWaits[id] = w
		a.Analytics.CountBy(w.actor, func(u *reportpb.Usage) { u.Agents.Silent++ })
	}
}

func (a *App) nextSilent() (time.Time, bool) {
	var at time.Time
	ok := false
	for id, w := range a.readyWaits {
		ag, found := a.State.AgentForPane(id)
		if !found || w.silent || ag.Ready || ag.StartAsks != "" || ag.StartedAt.IsZero() {
			continue
		}
		if due := ag.StartedAt.Add(core.SilentAfter); !ok || due.Before(at) {
			at, ok = due, true
		}
	}
	return at, ok
}

func (a *App) endedBeforeReady(paneID core.ID) {
	w, ok := a.readyWaits[paneID]
	if !ok {
		return
	}
	delete(a.readyWaits, paneID)
	a.Analytics.CountBy(w.actor, func(u *reportpb.Usage) { u.Agents.ExitedBeforeReady++ })
}

func (a *App) countStartAsk(what string) {
	switch {
	case what == "":
	case agent.StartQuestionOfMCP(what):
		a.count(func(u *reportpb.Usage) { u.Agents.StartAsks.McpServers++ })
	case what == agent.AskTrustFolder:
		a.count(func(u *reportpb.Usage) { u.Agents.StartAsks.TrustFolder++ })
	case what == agent.AskClaudeMDImports:
		a.count(func(u *reportpb.Usage) { u.Agents.StartAsks.ClaudeMdImports++ })
	case what == agent.AskChromeBrowser, what == agent.AskOnScreen:
	default:
		a.Analytics.Bug()
	}
}

func (a *App) countRestartCause(cause core.RestartCause) {
	switch cause {
	case core.RestartAsked:
		a.count(func(u *reportpb.Usage) { u.Agents.RestartCause.Asked++ })
	case core.RestartAfterAnswer:
		a.count(func(u *reportpb.Usage) { u.Agents.RestartCause.AfterAnswer++ })
	case core.RestartAfterSetting:
		a.count(func(u *reportpb.Usage) { u.Agents.RestartCause.AfterSetting++ })
	case core.RestartAfterAccount:
		a.count(func(u *reportpb.Usage) { u.Agents.RestartCause.AfterAccountChange++ })
	default:
		a.Analytics.Bug()
	}
}
