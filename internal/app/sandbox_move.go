package app

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (a *App) restartLeftBehind(spaceID core.ID) {
	sp, ok := a.State.Space(spaceID)
	if !ok {
		return
	}
	for _, p := range leftBehind(sp) {
		if p.Kind == core.PaneAgent {
			a.restartSandboxPane(p.ID)
			continue
		}
		a.stopLeftBehind(p, sp.Sandbox.Type)
	}
}

func leftBehind(sp core.Space) []core.Pane {
	var out []core.Pane
	for _, wt := range sp.Worktrees {
		for _, t := range wt.Tabs {
			for _, p := range t.Panes {
				if p.SandboxPick != nil || p.Sandbox.Unsandboxed {
					continue
				}
				if p.Sandbox.Phase == core.PhaseRunning && p.Sandbox.Type != sp.Sandbox.Type {
					out = append(out, p)
				}
			}
		}
	}
	return out
}

func (a *App) stopLeftBehind(p core.Pane, now core.SandboxType) {
	var gone func()
	if s, ok := a.sessions.lookup(p.ID); ok {
		a.saveHistory(p.ID, s)
		_, gone = a.closeSession(p.ID)
	}
	a.closeSandboxedAfter(p.ID, gone)
	if a.sbx.starting == nil {
		a.sbx.starting = map[core.ID]bool{}
	}
	a.sbx.starting[p.ID] = true
	ps := core.PaneSandbox{Type: p.Sandbox.Type, Phase: core.PhaseBlocked, Problem: leftBehindProblem(p.Sandbox.Type, now)}
	a.apply(a.now(), core.SetPaneSandbox{PaneID: p.ID, Sandbox: ps})
}

func leftBehindProblem(was, now core.SandboxType) string {
	return "This tab ran in the space's " + was.Name() + ", which stopped when the space moved to " + now.Name() + "."
}
