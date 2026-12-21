package kit

import (
	"image"
	"image/color"

	gf32 "gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

const FileMarkSize unit.Dp = 12

func FileMark(gtx layout.Context, size unit.Dp, c color.NRGBA) layout.Dimensions {
	h := gtx.Dp(size)
	w := h * 9 / 8
	sw := max(float32(gtx.Dp(1))*1.2, 1)
	fw, fh := float32(w), float32(h)
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(gf32.Pt(fw/2, sw/2))
	p.LineTo(gf32.Pt(fw-sw/2, fh-sw/2))
	p.LineTo(gf32.Pt(sw/2, fh-sw/2))
	p.Close()
	paint.FillShape(gtx.Ops, c, clip.Stroke{Path: p.End(), Width: sw}.Op())
	bar := max(int(sw+0.5), 1)
	x := (w - bar) / 2
	FillRectAt(gtx, image.Rect(x, h*38/100, x+bar, h*64/100), c)
	dot := max(h*12/100, bar)
	dx := (w - dot) / 2
	FillEllipse(gtx, image.Rect(dx, h*72/100, dx+dot, h*72/100+dot), c)
	return layout.Dimensions{Size: image.Pt(w, h)}
}
