package ui

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/fileicons"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) FileIcon(label, p string, size unit.Dp) layout.Widget {
	ic, _ := fileicons.For(p)
	c := color.NRGBA{R: uint8(ic.Colour >> 16), G: uint8(ic.Colour >> 8), B: uint8(ic.Colour), A: 0xff}
	return kit.LabelledBox("file-icon:"+label, func(gtx layout.Context) layout.Dimensions {
		c := theme.IconColour(c)
		px := gtx.Dp(size)
		sp := unit.Sp(float32(size) * 1.4)
		lgtx := gtx
		lgtx.Constraints = layout.Constraints{Max: image.Pt(px*4, px*4)}
		m := op.Record(gtx.Ops)
		dims := u.Label(theme.FontSeti, sp, c, string(ic.Rune)).Layout(lgtx)
		call := m.Stop()
		off := image.Pt((px-dims.Size.X)/2, (px-dims.Size.Y)/2)
		st := op.Offset(off).Push(gtx.Ops)
		call.Add(gtx.Ops)
		st.Pop()
		return layout.Dimensions{Size: image.Pt(px, px)}
	})
}

func (u *UI) diffTabFile(wt core.Worktree, tab core.Tab) string {
	if tab.Kind() == core.PaneEditor {
		return tab.Active().Path
	}
	if tab.Kind() != core.PaneDiff {
		return ""
	}
	var p string
	switch {
	case wt.PR.Branch.InDiff && wt.PR.Branch.Open:
		p = wt.PR.Branch.Selected
	case wt.PR.InDiff && wt.PR.Number > 0:
		p = wt.PR.Selected
	default:
		p = wt.Changes.Selected
	}
	if !core.SelectedFile(p) {
		return ""
	}
	return p
}
