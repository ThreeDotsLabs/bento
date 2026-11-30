package kit

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func WordsThen(gtx layout.Context, gap unit.Dp, words, buttons layout.Widget) layout.Dimensions {
	g := gtx.Dp(gap)
	bg := gtx
	bg.Constraints.Min = image.Point{}
	m := op.Record(gtx.Ops)
	bd := buttons(bg)
	bc := m.Stop()
	if bd.Size.X == 0 {
		g = 0
	}
	wg := gtx
	wg.Constraints.Min = image.Point{}
	wg.Constraints.Max.X = max(gtx.Constraints.Max.X-bd.Size.X-g, 0)
	m = op.Record(gtx.Ops)
	wd := words(wg)
	wc := m.Stop()
	h := max(wd.Size.Y, bd.Size.Y, gtx.Constraints.Min.Y)
	place := func(c op.CallOp, at image.Point) {
		defer op.Offset(at).Push(gtx.Ops).Pop()
		c.Add(gtx.Ops)
	}
	place(wc, image.Pt(0, (h-wd.Size.Y)/2))
	place(bc, image.Pt(wd.Size.X+g, (h-bd.Size.Y)/2))
	return layout.Dimensions{Size: image.Pt(wd.Size.X+g+bd.Size.X, h), Baseline: wd.Baseline}
}
