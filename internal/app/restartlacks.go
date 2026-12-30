package app

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/restart"
)

const restartSettles = 5 * time.Second

func (a *App) restartLacks(ag core.Agent) []string {
	sp, wt, p, ok := a.State.Pane(ag.PaneID)
	if !ok || a.now().Sub(ag.StartedAt) < restartSettles {
		return nil
	}
	had, ok := p.StartRecord()
	if !ok {
		return nil
	}
	read := restart.Read{Usual: a.State.Sandboxing.UsualNetwork}
	read.Command, _ = a.AgentCommand(sp.ID, had.Kind, core.CommandInputs{})
	if plan, ok := a.MCPSpacePlan(sp.ID); ok {
		read.Plan = &plan
	} else {
		a.RefreshMCPSpacePlan(sp.ID)
	}
	var out []string
	for _, l := range restart.Meant(restart.Restartable(restart.Diff(had, restart.Now(a.State, sp, wt, p, had, read))), p.Bento != a.AppVersion) {
		w := l.Words()
		if l.Key == restart.KeyAccount {
			if acc, ok := a.State.Account(core.ID(l.Now)); ok {
				w = "Account " + acc.Name
			}
		}
		out = append(out, w)
	}
	return out
}
