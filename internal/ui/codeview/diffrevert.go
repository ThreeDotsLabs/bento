package codeview

import (
	"fmt"
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const revertSlot unit.Dp = 20

type revertBlocks struct {
	blocks     []gitdiff.Block
	blockOf    map[*gitdiff.Line]int
	revertBtns []widget.Clickable
	on         bool
}

func (v *DiffPane) revertable(u *CodeView) bool {
	return v.Pr == 0 && !v.Branch && v.scope.All() && !u.State().Settings.ChangesStaged && v.doc == nil && !v.Diff.Binary
}

func (v *DiffPane) indexBlocks(d gitdiff.FileDiff) {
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
	for i := range v.Rows {
		r := &v.Rows[i]
		r.block = -1
		if r.Kind == DiffLine {
			for _, l := range []*gitdiff.Line{r.Left, r.Right, r.Line} {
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

func (v *DiffPane) textInset(gtx layout.Context) int {
	x := gtx.Dp(theme.DiffLineNoWidth) + gtx.Dp(theme.DiffGutterWidth)
	if v.Unified && v.on {
		x += gtx.Dp(revertSlot)
	}
	return x
}

func (v *DiffPane) drawRevert(u *CodeView, gtx layout.Context, wt core.Worktree, b, x, w int) {
	if b >= len(v.revertBtns) {
		return
	}
	c := &v.revertBtns[b]
	if c.Clicked(gtx) {
		v.revert(u, wt, []int{b})
	}
	defer op.Offset(image.Pt(x, 0)).Push(gtx.Ops).Pop()
	cgtx := gtx
	cgtx.Constraints = layout.Exact(image.Pt(w, v.CellH))
	u.ActionTip(cgtx, fmt.Sprintf("diff:revert:%d", b), "Rollback", keymap.DiffRevert, kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
		return u.Ringed(gtx, c, gtx.Dp(3), func(gtx layout.Context) layout.Dimensions { return v.revertFace(u, gtx, c, b) })
	})
}

func (v *DiffPane) revertFace(u *CodeView, gtx layout.Context, c *widget.Clickable, b int) layout.Dimensions {
	return c.Layout(gtx, kit.Labelled(fmt.Sprintf("diff-revert:%d", b), func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Min
		colour := theme.TextFaint
		if held, over := u.Held(c, fmt.Sprintf("diff-revert:%d", b)), c.Hovered(); held || over {
			colour = theme.Text
			st := op.Offset(image.Pt(gtx.Dp(2), gtx.Dp(1))).Push(gtx.Ops)
			kit.ChipFace(gtx, image.Pt(size.X-gtx.Dp(4), size.Y-gtx.Dp(2)), false, over, held)
			st.Pop()
		}
		px := gtx.Dp(14)
		st := op.Offset(image.Pt((size.X-px)/2, (size.Y-px)/2)).Push(gtx.Ops)
		u.Strokes.Chevrons(gtx, px, float32(gtx.Dp(1.4)), colour)
		st.Pop()
		return layout.Dimensions{Size: size}
	}))
}

func (v *DiffPane) blocksIn(from, to int) []int {
	if from > to {
		from, to = to, from
	}
	var out []int
	for i := max(from, 0); i <= to && i < len(v.Rows); i++ {
		if b := v.Rows[i].block; b >= 0 && (len(out) == 0 || out[len(out)-1] != b) {
			out = append(out, b)
		}
	}
	return out
}

func (v *DiffPane) selectedBlocks() []int {
	if s, ok := v.selectionLines(); ok {
		return v.blocksIn(s.from, s.to)
	}
	if v.sel.from != 0 || v.sel.to != 0 {
		return v.blocksIn(v.sel.from, v.sel.to)
	}
	return nil
}

func (v *DiffPane) rowBlock(i int) int {
	if i < 0 || i >= len(v.Rows) {
		return -1
	}
	return v.Rows[i].block
}

func (v *DiffPane) RevertHere(u *CodeView, wt core.Worktree) {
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
	if b := v.rowBlock(v.Hover); b >= 0 {
		v.revert(u, wt, []int{b})
	}
}

func (v *DiffPane) revert(u *CodeView, wt core.Worktree, bs []int) {
	var blocks []core.ChangeBlock
	for _, b := range bs {
		if b >= 0 && b < len(v.blocks) {
			blk := v.blocks[b]
			blocks = append(blocks, core.ChangeBlock{HunkID: blk.HunkID, From: blk.From, To: blk.To})
		}
	}
	if len(blocks) == 0 || v.Path == "" {
		return
	}
	v.sel, v.TextSel = lineSelection{}, textSelection{}
	if v.editRevert(u, bs) {
		return
	}
	u.Sink().Push(core.RevertChanges{WorktreeID: wt.ID, Path: v.Path, Blocks: blocks})
}

func (v *DiffPane) revertMenuItems(u *CodeView, wt core.Worktree, sel string) []menus.MenuItem {
	if !v.on {
		return nil
	}
	var items []menus.MenuItem
	if bs := v.selectedBlocks(); len(bs) > 0 {
		items = append(items, menus.MenuItem{Id: "diff-revert-selected", Label: fmt.Sprintf("Rollback %d Selected Changes", len(bs)), Hint: u.Hint(keymap.DiffRevert), Of: keymap.DiffRevert, Action: func() { v.revert(u, wt, bs) }})
	} else if b := v.rowBlock(v.MenuRow); b >= 0 {
		items = append(items, menus.MenuItem{Id: "diff-revert", Label: "Rollback Change", Hint: u.Hint(keymap.DiffRevert), Of: keymap.DiffRevert, Action: func() { v.revert(u, wt, []int{b}) }})
	}
	file := gitdiff.File{Path: sel}
	if u.Changes() != nil {
		if ch, ok := u.Changes().Changes(wt.ID); ok {
			for _, f := range ch.Files {
				if f.Path == sel {
					file = f
				}
			}
		}
	}
	items = append(items, menus.MenuItem{Id: "diff-rollback-file", Label: "Rollback File", Danger: true, Action: func() { u.Rollback(wt, []gitdiff.File{file}) }})
	return append(items, menus.Separator())
}
