package app

import (
	"context"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

func (a *App) noteCommitting(now time.Time, ev agent.Event) {
	at := ev.At
	if at.IsZero() {
		at = now
	}
	if ev.Hook == agent.HookPreToolUse {
		if a.committing == nil {
			a.committing = map[core.ID]time.Time{}
		}
		if _, ok := a.committing[ev.PaneID]; !ok {
			a.committing[ev.PaneID] = at
		}
		return
	}
	since, ok := a.committing[ev.PaneID]
	delete(a.committing, ev.PaneID)
	if !ok {
		return
	}
	sp, wt, p, ok := a.State.Pane(ev.PaneID)
	if !ok || sp.NoGit {
		return
	}
	ag, ok := a.State.Agent(p.AgentID)
	if !ok {
		return
	}
	dir := expandHome(a.Files, wt.Path)
	a.background(func() {
		oids, err := gitdiff.MadeSince(context.Background(), a.gitAt(dir), since.Add(-time.Second))
		if err != nil || len(oids) == 0 {
			return
		}
		a.post(func() { a.apply(a.now(), core.AgentCommitted{AgentID: ag.ID, OIDs: oids}) })
	})
}
