package ui

import (
	"image"
	"slices"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const nestDepthMax = 3

type nestHold struct {
	from  map[core.ID]string
	letGo map[core.ID]bool
	drawn uint64
	rows  []nestedRow
}

type nestedRow struct {
	wt    *core.Worktree
	depth int8
}

func (u *UI) nested(sp *core.Space, kept []*core.Worktree) []nestedRow {
	out := u.nest.rows[:0]
	defer func() { u.nest.rows = out[:0] }()
	if !slices.ContainsFunc(kept, func(wt *core.Worktree) bool { return wt.Parent != "" }) {
		for _, wt := range kept {
			out = append(out, nestedRow{wt: wt})
		}
		return out
	}
	shown := make(map[core.ID]bool, len(kept))
	for _, wt := range kept {
		shown[wt.ID] = true
	}
	children := map[core.ID][]*core.Worktree{}
	var roots []*core.Worktree
	for _, wt := range kept {
		if p := wt.Parent; p != "" && p != wt.ID && shown[p] {
			children[p] = append(children[p], wt)
			continue
		}
		roots = append(roots, wt)
	}
	placed := make(map[core.ID]bool, len(kept))
	var walk func(wt *core.Worktree, depth int8)
	walk = func(wt *core.Worktree, depth int8) {
		if placed[wt.ID] {
			return
		}
		placed[wt.ID] = true
		out = append(out, nestedRow{wt: wt, depth: depth})
		for _, c := range children[wt.ID] {
			walk(c, min(depth+1, nestDepthMax))
		}
	}
	for _, wt := range roots {
		depth := int8(0)
		if wt.Parent != "" && !u.parentThere(sp, wt.Parent) && u.nest.from[wt.ID] != "" && !u.nest.letGo[wt.Parent] {
			depth = 1
		}
		walk(wt, depth)
	}
	for _, wt := range kept {
		if !placed[wt.ID] {
			walk(wt, 0)
		}
	}
	for _, r := range out {
		if r.depth > 0 && u.parentThere(sp, r.wt.Parent) {
			u.nest.remember(r.wt.ID, parentName(sp, r.wt.Parent))
		}
	}
	return out
}

func (u *UI) parentThere(sp *core.Space, id core.ID) bool {
	for i := range sp.Worktrees {
		if sp.Worktrees[i].ID == id {
			return true
		}
	}
	return false
}

func parentName(sp *core.Space, id core.ID) string {
	for i := range sp.Worktrees {
		if sp.Worktrees[i].ID == id {
			return sp.Worktrees[i].DisplayName()
		}
	}
	return ""
}

func (u *UI) NestedFrom(sp *core.Space, wt *core.Worktree) string {
	name := parentName(sp, wt.Parent)
	if name == "" {
		return u.nest.from[wt.ID]
	}
	if ancestorsThere(sp, wt) > nestDepthMax {
		return name
	}
	return ""
}

func ancestorsThere(sp *core.Space, wt *core.Worktree) int {
	n := 0
	for id := wt.Parent; id != "" && n <= nestDepthMax; n++ {
		p := worktreeOf(sp, id)
		if p == nil {
			break
		}
		id = p.Parent
	}
	return n
}

func worktreeOf(sp *core.Space, id core.ID) *core.Worktree {
	for i := range sp.Worktrees {
		if sp.Worktrees[i].ID == id {
			return &sp.Worktrees[i]
		}
	}
	return nil
}

func (h *nestHold) remember(child core.ID, parent string) {
	if h.from[child] == parent {
		return
	}
	if h.from == nil {
		h.from = map[core.ID]string{}
	}
	h.from[child] = parent
}

func (u *UI) ReleaseNested() {
	if len(u.nest.from) > 0 {
		u.nest.from = nil
	}
}

func (u *UI) SpacesTreeDrawn() {
	if u.nest.drawn+1 < u.frameN || u.state.WindowAway {
		u.ReleaseNested()
	}
	u.nest.drawn = u.frameN
}

func (u *UI) LetChildrenGo(ids ...core.ID) {
	if u.nest.letGo == nil {
		u.nest.letGo = map[core.ID]bool{}
	}
	for _, id := range ids {
		u.nest.letGo[id] = true
	}
}

func (u *UI) FromWhenRoom(gtx layout.Context, id, parent string) layout.Dimensions {
	l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "from "+parent)
	l.MaxLines = 1
	measure := gtx
	measure.Constraints = layout.Constraints{Max: image.Pt(1<<20, gtx.Constraints.Max.Y)}
	m := op.Record(gtx.Ops)
	natural := l.Layout(measure)
	m.Stop()
	if natural.Size.X+gtx.Dp(theme.PadSmall) > gtx.Constraints.Max.X {
		return layout.Dimensions{}
	}
	return layout.Inset{Left: theme.PadSmall}.Layout(gtx, kit.LabelledBox(id, l.Layout))
}
