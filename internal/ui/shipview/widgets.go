package shipview

import (
	"math"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
)

func circle(gtx layout.Context, c f32.Point, r float32, col kit.Colour) {
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(f32.Pt(c.X+r, c.Y))
	p.Arc(f32.Pt(-r, 0), f32.Pt(-r, 0), 2*math.Pi)
	p.Close()
	paint.FillShape(gtx.Ops, col, clip.Outline{Path: p.End()}.Op())
}

func drawnWidth(gtx layout.Context, w layout.Widget) int {
	gtx.Constraints.Min.X = 0
	m := op.Record(gtx.Ops)
	d := w(gtx)
	m.Stop()
	return d.Size.X
}
