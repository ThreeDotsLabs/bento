package ui

import (
	"fmt"
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const revertSlot unit.Dp = 20

type revertBlocks struct {
	blocks     []gitdiff.Block
	blockOf    map[*gitdiff.Line]int
	revertBtns []widget.Clickable
	on         bool
}

func (v *diffPane) revertable(u *UI) bool {
	return v.pr == 0 && !v.branch && v.scope.All() && !u.state.Settings.ChangesStaged && v.doc == nil && !v.diff.Binary
}

func (v *diffPane) indexBlocks(d gitdiff.FileDiff) {
	v.blocks = gitdiff.Blocks(d)
	v.blockOf = map[*gitdiff.Line]int{}
	hunks := map[string]*gitdiff.Hunk{}
	for i := range d.Hunks {
		hunks[d.Hunks[i].ID] = &d.Hunks[i]
	}
	for bi, b := range v.blocks {
		h := hunks[b.HunkID]
		for li := b.From; li < b.To; li++ {
			v.blockOf[&h.Lines[li]] = bi
		}
	}
	for len(v.revertBtns) < len(v.blocks) {
		v.revertBtns = append(v.revertBtns, widget.Clickable{})
	}
	prev := -1
	for i := range v.rows {
		r := &v.rows[i]
		r.block = -1
		if r.kind == diffLine {
			for _, l := range []*gitdiff.Line{r.left, r.right, r.line} {
				if b, ok := v.blockOf[l]; ok && l.Kind != gitdiff.Context {
					r.block = b
					break
				}
			}
		}
		r.blockFirst = r.block >= 0 && r.block != prev
		prev = r.block
	}
}

func (v *diffPane) textInset(gtx layout.Context) int {
	x := gtx.Dp(theme.DiffLineNoWidth) + gtx.Dp(theme.DiffGutterWidth)
	if v.unified && v.on {
		x += gtx.Dp(revertSlot)
	}
	return x
}

func (v *diffPane) drawRevert(u *UI, gtx layout.Context, wt core.Worktree, b, x, w int) {
	if b >= len(v.revertBtns) {
		return
	}
	c := &v.revertBtns[b]
	if c.Clicked(gtx) {
		v.revert(u, wt, []int{b})
	}
	defer op.Offset(image.Pt(x, 0)).Push(gtx.Ops).Pop()
	cgtx := gtx
	cgtx.Constraints = layout.Exact(image.Pt(w, v.cellH))
	u.actionTip(cgtx, fmt.Sprintf("diff:revert:%d", b), "Rollback", keymap.DiffRevert, tipBelow, func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, labelled(fmt.Sprintf("diff-revert:%d", b), func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Min
			colour := theme.TextFaint
			if c.Hovered() {
				colour = theme.Text
				rr := clip.UniformRRect(image.Rectangle{Min: image.Pt(gtx.Dp(2), gtx.Dp(1)), Max: image.Pt(size.X-gtx.Dp(2), size.Y-gtx.Dp(1))}, gtx.Dp(3))
				paint.FillShape(gtx.Ops, theme.Selected, rr.Op(gtx.Ops))
			}
			px := gtx.Dp(14)
			st := op.Offset(image.Pt((size.X-px)/2, (size.Y-px)/2)).Push(gtx.Ops)
			u.strokes.chevrons(gtx, px, float32(gtx.Dp(1.4)), colour)
			st.Pop()
			return layout.Dimensions{Size: size}
		}))
	})
}

func (v *diffPane) blocksIn(from, to int) []int {
	if from > to {
		from, to = to, from
	}
	var out []int
	for i := max(from, 0); i <= to && i < len(v.rows); i++ {
		if b := v.rows[i].block; b >= 0 && (len(out) == 0 || out[len(out)-1] != b) {
			out = append(out, b)
		}
	}
	return out
}

func (v *diffPane) selectedBlocks() []int {
	if s, ok := v.selectionLines(); ok {
		return v.blocksIn(s.from, s.to)
	}
	if v.sel.from != 0 || v.sel.to != 0 {
		return v.blocksIn(v.sel.from, v.sel.to)
	}
	return nil
}

func (v *diffPane) rowBlock(i int) int {
	if i < 0 || i >= len(v.rows) {
		return -1
	}
	return v.rows[i].block
}

func (v *diffPane) revertHere(u *UI, wt core.Worktree) {
	if !v.on {
		return
	}
	if bs := v.selectedBlocks(); len(bs) > 0 {
		v.revert(u, wt, bs)
		return
	}
	if bs := v.editBlocks(); len(bs) > 0 {
		v.revert(u, wt, bs)
		return
	}
	if b := v.rowBlock(v.hover); b >= 0 {
		v.revert(u, wt, []int{b})
	}
}

func (v *diffPane) revert(u *UI, wt core.Worktree, bs []int) {
	var blocks []core.ChangeBlock
	for _, b := range bs {
		if b >= 0 && b < len(v.blocks) {
			blk := v.blocks[b]
			blocks = append(blocks, core.ChangeBlock{HunkID: blk.HunkID, From: blk.From, To: blk.To})
		}
	}
	if len(blocks) == 0 || v.path == "" {
		return
	}
	v.sel, v.textSel = lineSelection{}, textSelection{}
	if v.editRevert(u, bs) {
		return
	}
	u.sink.Push(core.RevertChanges{WorktreeID: wt.ID, Path: v.path, Blocks: blocks})
}

func (v *diffPane) revertMenuItems(u *UI, wt core.Worktree, sel string) []menuItem {
	if !v.on {
		return nil
	}
	var items []menuItem
	if bs := v.selectedBlocks(); len(bs) > 0 {
		items = append(items, menuItem{id: "diff-revert-selected", label: fmt.Sprintf("Rollback %d Selected Changes", len(bs)), hint: u.hint(keymap.DiffRevert), action: func() { v.revert(u, wt, bs) }})
	} else if b := v.rowBlock(v.menuRow); b >= 0 {
		items = append(items, menuItem{id: "diff-revert", label: "Rollback Change", hint: u.hint(keymap.DiffRevert), action: func() { v.revert(u, wt, []int{b}) }})
	}
	file := gitdiff.File{Path: sel}
	if u.changes != nil {
		if ch, ok := u.changes.Changes(wt.ID); ok {
			for _, f := range ch.Files {
				if f.Path == sel {
					file = f
				}
			}
		}
	}
	items = append(items, menuItem{id: "diff-rollback-file", label: "Rollback File", danger: true, action: func() { u.rollback(wt, []gitdiff.File{file}) }})
	return append(items, separator())
}
