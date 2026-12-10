package app

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (a *App) moveEndsTyped(now time.Time, panes []core.ID) {
	for _, pane := range panes {
		ag, ok := a.State.AgentForPane(pane)
		if !ok || !ag.InTurn() {
			continue
		}
		if !a.interruptAgent(now, ag) {
			from := core.ThisMac
			if _, wt, _, ok := a.State.Pane(pane); ok {
				from = a.State.PlaceName(wt.RemEnv)
			}
			name := agentNameOf(ag)
			a.apply(now, core.AddNotice{Notice: core.Notice{Title: "bento pressed Esc in " + name + "'s shell tab and nothing answered",
				Body: "The tab closes with the move all the same. What " + name + " writes after its files were copied stays in the old folder on " + from + "."}})
		}
	}
}

func agentNameOf(ag core.Agent) string {
	if ag.Name == "" {
		return string(core.AgentClaude)
	}
	return ag.Name
}
