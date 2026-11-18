package windowview

import (
	"image"
	"slices"

	"gioui.org/io/key"
	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (v *OverviewView) openFromPanel(u *WindowView, id core.ID) {
	v.Open(u, id)
	v.fromPanel = id
}

func (b *OvBoard) rowsCard(u *WindowView) bool {
	v := &u.Overview
	id := v.fromPanel
	if id == "" || id != u.State().Overview.Selected {
		return false
	}
	if front := u.State().InFront(); front != "" && front != id {
		v.fromPanel = ""
		return false
	}
	return true
}

func (u *WindowView) panelLead(ag *core.Agent) bool {
	if front := u.State().InFront(); front != "" {
		return ag.PaneID == front
	}
	return ag.PaneID == u.State().Overview.Selected && !u.Overview.Board.onStack(u)
}

func (u *WindowView) DockKeeps(a keymap.Action) bool {
	if !u.DockHasKeys() {
		return false
	}
	info, ok := keymap.Lookup(a)
	return ok && slices.Contains(u.Scopes(), info.Scope)
}

func (u *WindowView) PanelInOverview() bool {
	return u.FocusArea() == uiview.AreaAgents && u.OverviewPanelShown()
}

func (b *OvBoard) toPanel(u *WindowView) bool {
	if !u.OverviewPanelShown() {
		return false
	}
	b.panelFrom = u.State().Overview.Selected
	if _, ok := u.State().AgentForPane(b.panelFrom); !ok {
		for _, r := range u.Agents.Rows(u) {
			if r.Agent != nil {
				b.settleOn(u, r.Agent.PaneID)
				break
			}
		}
	}
	u.SetFocusArea(uiview.AreaAgents)
	return true
}

func (b *OvBoard) toBoard(u *WindowView) {
	u.SetFocusArea(uiview.AreaOverview)
	if _, ok := b.Find(u.State().Overview.Selected); ok {
		b.reveal = true
		return
	}
	if _, ok := b.Find(b.panelFrom); ok {
		b.settleOn(u, b.panelFrom)
		return
	}
	for i := range b.Shown {
		if !b.Shown[i].Gap {
			b.settleOn(u, b.Shown[i].It.PaneID)
			return
		}
	}
}

func (u *WindowView) PanelKey(e key.Event) bool {
	b := &u.Overview.Board
	if e.Modifiers != 0 {
		return false
	}
	back := key.NameRightArrow
	if u.OverviewPanelRight() {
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
		if ag, ok := u.State().AgentForPane(u.State().Overview.Selected); ok && u.panelListed(ag.ID) {
			u.Overview.openFromPanel(u, ag.PaneID)
		}
	case back:
		b.toBoard(u)
	case key.NameLeftArrow, key.NameRightArrow:
	default:
		return false
	}
	return true
}

func (u *WindowView) panelListed(id core.ID) bool {
	for _, r := range u.Agents.Rows(u) {
		if r.Agent != nil && r.Agent.ID == id {
			return true
		}
	}
	return false
}

func (u *WindowView) movePanelSelection(step int) {
	var panes []core.ID
	for _, r := range u.Agents.Rows(u) {
		if r.Agent != nil {
			panes = append(panes, r.Agent.PaneID)
		}
	}
	if len(panes) == 0 {
		return
	}
	cur := -1
	for i, p := range panes {
		if p == u.State().Overview.Selected {
			cur = i
		}
	}
	if cur < 0 {
		sel := u.State().Overview.Selected
		if beside, known := u.Agents.BesideFolded(u, func(a *core.Agent) bool { return a.PaneID == sel }, step); known {
			if beside != nil {
				u.Overview.Board.SelectTile(u, beside.PaneID)
				u.Agents.revealPane = beside.PaneID
			}
			return
		}
	}
	next := min(max(cur+step, 0), len(panes)-1)
	if cur < 0 {
		next = 0
	}
	u.Overview.Board.SelectTile(u, panes[next])
	u.Agents.revealPane = panes[next]
}

func (b *OvBoard) panelHints(u *WindowView, out []ovHint) []ovHint {
	back := "→"
	if u.OverviewPanelRight() {
		back = "←"
	}
	out = append(out, ovHint{keys: "↑ ↓", Does: "Move", Id: "panel-move"})
	if ag, ok := u.State().AgentForPane(u.State().Overview.Selected); ok && u.panelListed(ag.ID) {
		out = append(out, ovHint{keys: "return", Does: "Open", Id: "open", strong: true, run: func() { u.Overview.openFromPanel(u, ag.PaneID) }})
	}
	return append(out,
		ovHint{keys: back, Does: "Back to Board", Id: "panel-board", run: func() { b.toBoard(u) }},
		ovHint{keys: "esc", Does: "Back to Board", Id: "panel-esc", run: func() { b.toBoard(u) }})
}

func (b *OvBoard) panelRing(u *WindowView, gtx layout.Context, s *OvShown, size image.Point) {
	rad := gtx.Dp(ovTileR)
	full := image.Rectangle{Max: size}
	u.Strokes.Rrect(gtx, full.Inset(-gtx.Dp(3)), rad+gtx.Dp(3), float32(gtx.Dp(4)), theme.Mix(theme.Bg, theme.Accent, 0.28))
	u.Strokes.Rrect(gtx, full, rad, float32(gtx.Dp(1)), theme.Border)
	kit.LabelledBox("overview-ringed:"+string(s.It.PaneID), menus.Nothing)(gtx)
}
