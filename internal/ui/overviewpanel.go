package ui

import (
	"image"
	"slices"

	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (v *overviewView) openFromPanel(u *UI, id core.ID) {
	v.open(u, id)
	v.fromPanel = id
}

func (b *ovBoard) rowsCard(u *UI) bool {
	v := &u.overview
	id := v.fromPanel
	if id == "" || id != u.state.Overview.Selected {
		return false
	}
	if front := u.state.InFront(); front != "" && front != id {
		v.fromPanel = ""
		return false
	}
	return true
}

func (u *UI) panelLead(ag *core.Agent) bool {
	if front := u.state.InFront(); front != "" {
		return ag.PaneID == front
	}
	return ag.PaneID == u.state.Overview.Selected && !u.overview.board.onStack(u)
}

func (u *UI) dockKeeps(a keymap.Action) bool {
	if !u.dockHasKeys() {
		return false
	}
	info, ok := keymap.Lookup(a)
	return ok && slices.Contains(u.scopes(), info.Scope)
}

func (u *UI) panelInOverview() bool {
	return u.focusArea == areaAgents && u.overviewPanel() != nil
}

func (b *ovBoard) toPanel(u *UI) bool {
	if u.overviewPanel() == nil {
		return false
	}
	b.panelFrom = u.state.Overview.Selected
	if _, ok := u.state.AgentForPane(b.panelFrom); !ok {
		for _, r := range u.agents.rows(u) {
			if r.agent != nil {
				b.settleOn(u, r.agent.PaneID)
				break
			}
		}
	}
	u.focusArea = areaAgents
	return true
}

func (b *ovBoard) toBoard(u *UI) {
	u.focusArea = areaOverview
	if _, ok := b.find(u.state.Overview.Selected); ok {
		b.reveal = true
		return
	}
	if _, ok := b.find(b.panelFrom); ok {
		b.settleOn(u, b.panelFrom)
		return
	}
	for i := range b.shown {
		if !b.shown[i].gap {
			b.settleOn(u, b.shown[i].it.PaneID)
			return
		}
	}
}

func (u *UI) panelKey(e key.Event) bool {
	b := &u.overview.board
	if e.Modifiers != 0 {
		return false
	}
	back := key.NameRightArrow
	if s := u.overviewPanel(); s != nil && s.right {
		back = key.NameLeftArrow
	}
	switch e.Name {
	case key.NameUpArrow, key.NameDownArrow:
		step := 1
		if e.Name == key.NameUpArrow {
			step = -1
		}
		u.movePanelSelection(step)
	case key.NameReturn:
		if ag, ok := u.state.AgentForPane(u.state.Overview.Selected); ok && u.panelListed(ag.ID) {
			u.overview.openFromPanel(u, ag.PaneID)
		}
	case back:
		b.toBoard(u)
	case key.NameLeftArrow, key.NameRightArrow:
	default:
		return false
	}
	return true
}

func (u *UI) panelListed(id core.ID) bool {
	for _, r := range u.agents.rows(u) {
		if r.agent != nil && r.agent.ID == id {
			return true
		}
	}
	return false
}

func (u *UI) movePanelSelection(step int) {
	var panes []core.ID
	for _, r := range u.agents.rows(u) {
		if r.agent != nil {
			panes = append(panes, r.agent.PaneID)
		}
	}
	if len(panes) == 0 {
		return
	}
	cur := -1
	for i, p := range panes {
		if p == u.state.Overview.Selected {
			cur = i
		}
	}
	if cur < 0 {
		sel := u.state.Overview.Selected
		if beside, known := u.agents.besideFolded(u, func(a *core.Agent) bool { return a.PaneID == sel }, step); known {
			if beside != nil {
				u.overview.board.selectTile(u, beside.PaneID)
				u.agents.revealPane = beside.PaneID
			}
			return
		}
	}
	next := min(max(cur+step, 0), len(panes)-1)
	if cur < 0 {
		next = 0
	}
	u.overview.board.selectTile(u, panes[next])
	u.agents.revealPane = panes[next]
}

func (b *ovBoard) panelHints(u *UI, out []ovHint) []ovHint {
	back := "→"
	if s := u.overviewPanel(); s != nil && s.right {
		back = "←"
	}
	out = append(out, ovHint{keys: "↑ ↓", does: "Move", id: "panel-move"})
	if ag, ok := u.state.AgentForPane(u.state.Overview.Selected); ok && u.panelListed(ag.ID) {
		out = append(out, ovHint{keys: "return", does: "Open", id: "open", strong: true, run: func() { u.overview.openFromPanel(u, ag.PaneID) }})
	}
	return append(out,
		ovHint{keys: back, does: "Back to Board", id: "panel-board", run: func() { b.toBoard(u) }},
		ovHint{keys: "esc", does: "Back to Board", id: "panel-esc", run: func() { b.toBoard(u) }})
}

func (b *ovBoard) panelRing(u *UI, gtx layout.Context, s *ovShown, size image.Point) {
	rad := gtx.Dp(ovTileR)
	full := image.Rectangle{Max: size}
	u.strokes.rrect(gtx, full.Inset(-gtx.Dp(3)), rad+gtx.Dp(3), float32(gtx.Dp(4)), theme.Mix(theme.Bg, theme.Accent, 0.28))
	u.strokes.rrect(gtx, full, rad, float32(gtx.Dp(1)), theme.Border)
	labelledBox("overview-ringed:"+string(s.it.PaneID), nothing)(gtx)
}
