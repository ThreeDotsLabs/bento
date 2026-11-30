package codeview

import (
	"image"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *CodeView) lineNote(gtx layout.Context, text string, lineH int) layout.Dimensions {
	tail, padX, padY, r := gtx.Dp(5), gtx.Dp(6), gtx.Dp(1), gtx.Dp(4)
	if lineH == 0 {
		tail = 0
	}
	m := op.Record(gtx.Ops)
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(max(gtx.Constraints.Max.X-tail-2*padX, 0), gtx.Constraints.Max.Y)}
	words := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text)
	words.MaxLines = 0
	dims := words.Layout(lgtx)
	call := m.Stop()

	w, h := dims.Size.X+2*padX, dims.Size.Y+2*padY
	top := max((lineH-h)/2, 0)
	mid := top + h/2
	kit.FillRoundRectAt(gtx, image.Rect(tail, top, tail+w, top+h), theme.SurfaceRaised, r)
	if tail == 0 {
		off := op.Offset(image.Pt(padX, top+padY)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		off.Pop()
		return layout.Dimensions{Size: image.Pt(w, top+h)}
	}
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(f32.Pt(float32(tail+1), float32(mid-tail)))
	p.LineTo(f32.Pt(0, float32(mid)))
	p.LineTo(f32.Pt(float32(tail+1), float32(mid+tail)))
	p.Close()
	paint.FillShape(gtx.Ops, theme.SurfaceRaised, clip.Outline{Path: p.End()}.Op())

	off := op.Offset(image.Pt(tail+padX, top+padY)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	off.Pop()
	return layout.Dimensions{Size: image.Pt(tail+w, top+h)}
}
