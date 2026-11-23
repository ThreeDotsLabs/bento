package windowview

import (
	"image"

	"gioui.org/io/key"
	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *WindowView) RestArea() uiview.FocusArea {
	if u.OverviewOpen() {
		return uiview.AreaOverview
	}
	return uiview.AreaPane
}

func FoldedDot(key string) layout.Widget {
	return kit.LabelledBox("strip-folded:"+key, func(gtx layout.Context) layout.Dimensions {
		d := gtx.Dp(7)
		kit.FillRoundRect(gtx, image.Pt(d, d), theme.Accent, d/2)
		return layout.Dimensions{Size: image.Pt(d, d)}
	})
}

func (v *OverviewView) takesConciergeEsc(u *WindowView, e key.Event) bool {
	if !u.OverviewOpen() || e.Name != key.NameEscape || e.Modifiers != 0 {
		return false
	}
	if !u.ConciergePeeking() {
		return false
	}
	if e.State == key.Press {
		u.OverviewEscape()
	}
	return true
}

type ovTree struct {
	space, worktree, sel core.ID
}

func (v *OverviewView) FromSpaces(u *WindowView, sp *core.Space, wt *core.Worktree) {
	v.tree = ovTree{space: sp.ID}
	if wt != nil {
		v.tree.worktree, v.tree.sel = wt.ID, u.State().Overview.Selected
		v.Board.wantWorktree, v.Board.wantIn = wt.ID, ovScope(&u.State().Overview)
	}
}

func (u *WindowView) SpacesGo(sp *core.Space, wt *core.Worktree) {
	if wt != nil {
		u.Sink().Push(core.OpenWorktree{ID: wt.ID})
		return
	}
	u.Sink().Push(core.SelectSpace{ID: sp.ID})
}

func (b *OvBoard) pickWorktree(u *WindowView, v *OverviewView) {
	id := b.wantWorktree
	if id == "" || ovScope(&u.State().Overview) != b.wantIn {
		return
	}
	b.wantWorktree = ""
	for i := range b.Shown {
		if s := &b.Shown[i]; !s.Gap && s.It.WorktreeID == id {
			b.SelectTile(u, s.It.PaneID)
			v.tree.sel = s.It.PaneID
			return
		}
	}
}

func (v *OverviewView) overviewWorktree(u *WindowView) (*core.Space, *core.Worktree) {
	if id := u.State().InFront(); id != "" {
		if p, ok := v.Board.placeOf(u, id); ok {
			return p.space, p.wt
		}
	}
	sel := u.State().Overview.Selected
	if v.tree.worktree != "" && sel == v.tree.sel {
		return u.worktreeRef(v.tree.worktree)
	}
	if sel == "" || v.Board.onStack(u) {
		return nil, nil
	}
	if p, ok := v.Board.placeOf(u, sel); ok {
		return p.space, p.wt
	}
	return nil, nil
}

func (u *WindowView) worktreeRef(id core.ID) (*core.Space, *core.Worktree) {
	for i := range u.State().Spaces {
		sp := &u.State().Spaces[i]
		for j := range sp.Worktrees {
			if sp.Worktrees[j].ID == id {
				return sp, &sp.Worktrees[j]
			}
		}
	}
	return nil, nil
}

func (u *WindowView) DockWorktree() (core.Worktree, bool) {
	if u.OverviewOpen() {
		if _, wt := u.Overview.overviewWorktree(u); wt != nil {
			return *wt, true
		}
	}
	return u.State().ActiveWorktree()
}

func (u *WindowView) DockSpace() (core.Space, bool) {
	if u.OverviewOpen() {
		if sp, _ := u.Overview.overviewWorktree(u); sp != nil {
			return *sp, true
		}
	}
	return u.State().Space(u.State().ActiveSpaceID)
}

func (u *WindowView) SpacesChosen() (*core.Space, *core.Worktree) {
	if !u.OverviewOpen() {
		sp, wt := u.worktreeRef(u.State().ActiveWorktreeID)
		if sp == nil {
			for i := range u.State().Spaces {
				if u.State().Spaces[i].ID == u.State().ActiveSpaceID {
					return &u.State().Spaces[i], nil
				}
			}
		}
		return sp, wt
	}
	sp, wt := u.Overview.overviewWorktree(u)
	if sp == nil {
		sp, wt = u.worktreeRef(u.State().ActiveWorktreeID)
	}
	if id := u.Overview.tree.space; id != "" && (sp == nil || sp.ID != id) {
		sp, wt = nil, nil
		for i := range u.State().Spaces {
			if s := &u.State().Spaces[i]; s.ID == id {
				sp = s
				if len(s.Worktrees) > 0 {
					wt = &s.Worktrees[0]
				}
			}
		}
	}
	return sp, wt
}

func (u *WindowView) SpacesAt() (space, worktree core.ID) {
	if !u.OverviewOpen() {
		return u.State().ActiveSpaceID, u.State().ActiveWorktreeID
	}
	sp, wt := u.SpacesChosen()
	if sp != nil {
		space = sp.ID
	}
	if wt != nil {
		worktree = wt.ID
	}
	return space, worktree
}
