package uiview

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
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

func FlowRowMiddle(gtx layout.Context, gapX, gapY unit.Dp, ws ...layout.Widget) layout.Dimensions {
	maxW, gx, gy := gtx.Constraints.Max.X, gtx.Dp(gapX), gtx.Dp(gapY)
	cgtx := gtx
	cgtx.Constraints.Min = image.Point{}
	type placed struct {
		call op.CallOp
		size image.Point
		x    int
	}
	var line []placed
	x, y, width := 0, 0, 0
	flush := func() {
		rowH := 0
		for _, p := range line {
			rowH = max(rowH, p.size.Y)
		}
		for _, p := range line {
			st := op.Offset(image.Pt(p.x, y+(rowH-p.size.Y)/2)).Push(gtx.Ops)
			p.call.Add(gtx.Ops)
			st.Pop()
		}
		if len(line) > 0 {
			y += rowH
		}
		line = line[:0]
	}
	for _, w := range ws {
		m := op.Record(gtx.Ops)
		d := w(cgtx)
		call := m.Stop()
		if d.Size.X == 0 {
			continue
		}
		if x > 0 && x+d.Size.X > maxW {
			flush()
			x, y = 0, y+gy
		}
		line = append(line, placed{call: call, size: d.Size, x: x})
		width = max(width, x+d.Size.X)
		x += d.Size.X + gx
	}
	flush()
	return layout.Dimensions{Size: image.Pt(width, y)}
}

type PRMarks struct {
	Open, Link, Suggest widget.Clickable
	Tip, WantTip        kit.Tooltip
}
