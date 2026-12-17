package kit

import (
	"image"
	"image/color"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *Kit) RowMark(gtx layout.Context, c *widget.Clickable, t *Tooltip, id string, ink layout.Widget) layout.Dimensions {
	m := op.Record(gtx.Ops)
	u.markOver = c != nil && (c.Hovered() || t != nil && t.Pinned)
	dims := ink(gtx)
	u.markOver = false
	call := m.Stop()
	call.Add(gtx.Ops)
	if dims.Size.X == 0 {
		return dims
	}
	half := gtx.Dp(theme.PadSmall) / 2
	h := max(gtx.Dp(theme.RowHeight), dims.Size.Y)
	top := (dims.Size.Y - h) / 2
	area := image.Rect(half, top, dims.Size.X+half, top+h)
	agtx := gtx
	agtx.Constraints = layout.Exact(area.Size())
	fill := func(gtx layout.Context) layout.Dimensions {
		if c != nil {
			semantic.LabelOp(id).Add(gtx.Ops)
		}
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}
	hit := fill
	if c != nil {
		hit = func(gtx layout.Context) layout.Dimensions { return c.Layout(gtx, fill) }
	}
	off := op.Offset(area.Min).Push(gtx.Ops)
	if t != nil {
		u.HoverArea(agtx, t, hit)
	} else {
		hit(agtx)
	}
	off.Pop()
	return dims
}

func (u *Kit) RowMarkCard(gtx layout.Context, t *Tooltip, id string, row image.Point, card layout.Widget) {
	if card == nil || !t.Showing(gtx.Now) || u.modalOf() != "" {
		return
	}
	u.StickyTooltipBox(gtx, t, "tooltip:"+id, row, TipRight, 340, card)
}

func (u *Kit) OnRowMark(gtx layout.Context, marks ...*Tooltip) bool {
	p := u.PointerAt.Round()
	for _, t := range marks {
		if shown, _, ok := gtx.Source.Shown(&t.Tag); ok && p.In(shown) {
			return true
		}
	}
	return false
}

func (u *Kit) MarkInk(c color.NRGBA) color.NRGBA {
	if !u.markOver {
		return c
	}
	return InkOver(c)
}

func InkOver(c color.NRGBA) color.NRGBA {
	if c == theme.TextDim || c == theme.TextFaint {
		return theme.Text
	}
	return theme.Mix(c, theme.Text, 0.35)
}
