package kit

import (
	"image"

	"gioui.org/gesture"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func ValueFace(gtx layout.Context, h *gesture.Hover, open bool, w layout.Widget) layout.Dimensions {
	over := h.Update(gtx.Source)
	m := op.Record(gtx.Ops)
	dims := w(gtx)
	call := m.Stop()
	if over || open {
		x, y := gtx.Dp(4), gtx.Dp(1)
		FillRoundRectAt(gtx, image.Rect(-x, -y, dims.Size.X+x, dims.Size.Y+y), theme.BorderLight, gtx.Dp(theme.Radius))
	}
	call.Add(gtx.Ops)
	area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
	h.Add(gtx.Ops)
	area.Pop()
	return dims
}
