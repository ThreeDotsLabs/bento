package ui

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) restArea() focusArea {
	if u.overviewOpen() {
		return areaOverview
	}
	return areaPane
}

func (u *UI) dockHasKeys() bool {
	if !u.overviewOpen() {
		return false
	}
	id := windowOfArea(u.focusArea)
	return id != twNone && u.columnOf(id) != nil
}

func (u *UI) overviewRailButton(id toolWindowID) {
	s := u.sideOf(id)
	if !s.folded {
		u.toggleToolWindow(id)
		return
	}
	if s.peek && u.docks.shown(id) {
		u.closePeek()
		return
	}
	if !u.docks.shown(id) {
		if sp, ok := u.activeNoGit(); ok && gitWindow(id) {
			u.sayNoGit(sp)
			return
		}
		u.showToolWindow(id)
	}
	if !u.docks.shown(id) {
		return
	}
	s.peek = true
	u.focusWindow(id)
}

func (u *UI) focusWindow(id toolWindowID) {
	u.focusArea, u.lastToolWindow = toolWindows[id].area, id
	if id == twConcierge {
		u.term.refocus = core.CallerConcierge
	}
}

func (u *UI) peeking() bool {
	for i := range u.sides {
		if s := &u.sides[i]; s.folded && s.peek {
			return true
		}
	}
	return false
}

func (u *UI) closePeek() {
	for i := range u.sides {
		s := &u.sides[i]
		if !s.peek {
			continue
		}
		s.peek = false
		if id := windowOfArea(u.focusArea); id != twNone && u.sideOf(id) == s {
			u.focusArea = areaOverview
			u.leaveField = u.inField
			u.overview.deck.focusFor = ""
			u.overview.deck.rootFocus = !u.overviewInside()
		}
	}
}

func (u *UI) layoutPeek(gtx layout.Context) {
	box := image.Rectangle{Max: gtx.Constraints.Max}
	for i := range u.sides {
		s := &u.sides[i]
		if !s.folded || !s.peek {
			continue
		}
		for {
			ev, ok := gtx.Event(pointer.Filter{Target: &s.peekTag, Kinds: pointer.Press})
			if !ok {
				break
			}
			if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Press {
				u.closePeek()
			}
		}
		if !s.peek {
			continue
		}
		size := box.Size()
		beside := clip.Rect(box).Push(gtx.Ops)
		event.Op(gtx.Ops, &s.peekTag)
		beside.Pop()
		w := min(gtx.Dp(s.width(u)), size.X)
		x, edge := box.Min.X, box.Min.X+w
		if s.right {
			x, edge = box.Max.X-w, box.Max.X-w-1
		}
		cgtx := gtx
		cgtx.Constraints = layout.Exact(image.Pt(w, size.Y))
		t := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		name := "peek:left"
		if s.right {
			name = "peek:right"
		}
		labelledBox(name, func(gtx layout.Context) layout.Dimensions {
			area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
			event.Op(gtx.Ops, &s.peekBlock)
			area.Pop()
			return u.layoutSide(gtx, s)
		})(cgtx)
		t.Pop()
		fillRectAt(gtx, image.Rect(edge, 0, edge+1, size.Y), theme.Border)
	}
}

func (u *UI) foldedAway(id toolWindowID) bool {
	s := u.sideOf(id)
	return u.docks.shown(id) && s.folded && !s.peek
}

func foldedDot(key string) layout.Widget {
	return labelledBox("strip-folded:"+key, func(gtx layout.Context) layout.Dimensions {
		d := gtx.Dp(7)
		fillRoundRect(gtx, image.Pt(d, d), theme.Accent, d/2)
		return layout.Dimensions{Size: image.Pt(d, d)}
	})
}

func (v *overviewView) takesConciergeEsc(u *UI, e key.Event) bool {
	if !u.overviewOpen() || e.Name != key.NameEscape || e.Modifiers != 0 {
		return false
	}
	if !u.sideOf(twConcierge).peek {
		return false
	}
	if e.State == key.Press {
		u.overviewEscape()
	}
	return true
}

type ovTree struct {
	space, worktree, sel core.ID
}

func (v *overviewView) fromSpaces(u *UI, sp *core.Space, wt *core.Worktree) {
	v.tree = ovTree{space: sp.ID}
	if wt != nil {
		v.tree.worktree, v.tree.sel = wt.ID, u.state.Overview.Selected
		v.board.wantWorktree, v.board.wantIn = wt.ID, u.state.Overview.Space
	}
}

func (u *UI) spacesGo(sp *core.Space, wt *core.Worktree) {
	if wt != nil {
		u.sink.Push(core.OpenWorktree{ID: wt.ID})
		return
	}
	u.sink.Push(core.SelectSpace{ID: sp.ID})
}

func (b *ovBoard) pickWorktree(u *UI, v *overviewView) {
	id := b.wantWorktree
	if id == "" || u.state.Overview.Space != b.wantIn {
		return
	}
	b.wantWorktree = ""
	for i := range b.shown {
		if s := &b.shown[i]; !s.gap && s.it.WorktreeID == id {
			b.selectTile(u, s.it.PaneID)
			v.tree.sel = s.it.PaneID
			return
		}
	}
}

func (v *overviewView) overviewWorktree(u *UI) (*core.Space, *core.Worktree) {
	if id := u.state.InFront(); id != "" {
		if p, ok := v.board.placeOf(u, id); ok {
			return p.space, p.wt
		}
	}
	sel := u.state.Overview.Selected
	if v.tree.worktree != "" && sel == v.tree.sel {
		return u.worktreeRef(v.tree.worktree)
	}
	if sel == "" || v.board.onStack(u) {
		return nil, nil
	}
	if p, ok := v.board.placeOf(u, sel); ok {
		return p.space, p.wt
	}
	return nil, nil
}

func (u *UI) worktreeRef(id core.ID) (*core.Space, *core.Worktree) {
	for i := range u.state.Spaces {
		sp := &u.state.Spaces[i]
		for j := range sp.Worktrees {
			if sp.Worktrees[j].ID == id {
				return sp, &sp.Worktrees[j]
			}
		}
	}
	return nil, nil
}

func (u *UI) dockWorktree() (core.Worktree, bool) {
	if u.overviewOpen() {
		if _, wt := u.overview.overviewWorktree(u); wt != nil {
			return *wt, true
		}
	}
	return u.state.ActiveWorktree()
}

func (u *UI) dockSpace() (core.Space, bool) {
	if u.overviewOpen() {
		if sp, _ := u.overview.overviewWorktree(u); sp != nil {
			return *sp, true
		}
	}
	return u.state.Space(u.state.ActiveSpaceID)
}

func (u *UI) spacesChosen() (*core.Space, *core.Worktree) {
	if !u.overviewOpen() {
		sp, wt := u.worktreeRef(u.state.ActiveWorktreeID)
		if sp == nil {
			for i := range u.state.Spaces {
				if u.state.Spaces[i].ID == u.state.ActiveSpaceID {
					return &u.state.Spaces[i], nil
				}
			}
		}
		return sp, wt
	}
	sp, wt := u.overview.overviewWorktree(u)
	if sp == nil {
		sp, wt = u.worktreeRef(u.state.ActiveWorktreeID)
	}
	if id := u.overview.tree.space; id != "" && (sp == nil || sp.ID != id) {
		sp, wt = nil, nil
		for i := range u.state.Spaces {
			if s := &u.state.Spaces[i]; s.ID == id {
				sp = s
				if len(s.Worktrees) > 0 {
					wt = &s.Worktrees[0]
				}
			}
		}
	}
	return sp, wt
}

func (u *UI) spacesAt() (space, worktree core.ID) {
	if !u.overviewOpen() {
		return u.state.ActiveSpaceID, u.state.ActiveWorktreeID
	}
	sp, wt := u.spacesChosen()
	if sp != nil {
		space = sp.ID
	}
	if wt != nil {
		worktree = wt.ID
	}
	return space, worktree
}
