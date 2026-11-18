package uiview

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func FlowRow(gtx layout.Context, gapX, gapY unit.Dp, ws ...layout.Widget) layout.Dimensions {
	maxW, gx, gy := gtx.Constraints.Max.X, gtx.Dp(gapX), gtx.Dp(gapY)
	cgtx := gtx
	cgtx.Constraints.Min = image.Point{}
	x, y, rowH, width := 0, 0, 0, 0
	for _, w := range ws {
		m := op.Record(gtx.Ops)
		d := w(cgtx)
		call := m.Stop()
		if x > 0 && x+d.Size.X > maxW {
			x, y, rowH = 0, y+rowH+gy, 0
		}
		st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		st.Pop()
		rowH, width = max(rowH, d.Size.Y), max(width, x+d.Size.X)
		x += d.Size.X + gx
	}
	return layout.Dimensions{Size: image.Pt(width, y+rowH)}
}
