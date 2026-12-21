package app

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
)

func (a *App) replanForMacSwitch() {
	for _, p := range a.State.KeptPanes() {
		st, agentDir, ok := a.keptPlanOf(p.ID)
		if !ok {
			continue
		}
		a.background(func() {
			st.dir = dirOrHome(a.Files, st.wtPath)
			if abs, err := spaceconfig.ResolveDir(a.Files, st.dir, agentDir); err == nil {
				st.dir = abs
			}
			uses := a.planUses(st)
			shown := make([]core.MCPServerUse, 0, len(uses))
			for _, u := range uses {
				shown = append(shown, useShown(u))
			}
			a.post(func() {
				if _, _, _, ok := a.State.Pane(st.pane); ok {
					a.apply(a.now(), core.SetPaneMCP{PaneID: st.pane, Uses: shown, Kept: true})
				}
			})
		})
	}
}

func (a *App) keptPlanOf(paneID core.ID) (mcpStart, string, bool) {
	sp, wt, p, ok := a.State.Pane(paneID)
	if !ok || p.HelperTerm == "" || a.State.WorktreePlace(wt).ServerKeepsItsPrograms() || p.Kind != core.PaneAgent {
		return mcpStart{}, "", false
	}
	kind := a.keptKind(p.ID)
	sb := a.paneSandbox(sp, p)
	st := a.mcpStartFor(p.ID, sp, wt, kind, "", sb.On(), !sb.On() || sb.Home == core.HomeShared, codexRouteOf(kind, codexWhere{sandboxed: sb.On(), controlled: a.controlled(kind, kind.Name()), helper: true}))
	st.base, st.running = a.keptMCPBase(), true
	st.macLocalhost = sandbox.SharesMacLocalhost(sb)
	if sb.Type.Containers() {
		st.managed = false
	}
	return st, p.AgentDir, true
}
