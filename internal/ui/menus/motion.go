package menus

import (
	"image"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
)

type Arrival struct {
	At time.Time
}

func (a *Arrival) Reset() { a.At = time.Time{} }

func arrive(gtx layout.Context, origin image.Point, p, scale float32) func() {
	if p >= 1 {
		return func() {}
	}
	fade := paint.PushOpacity(gtx.Ops, p)
	o := f32.Pt(float32(origin.X), float32(origin.Y))
	grow := op.Affine(f32.Affine2D{}.Scale(o, f32.Pt(scale, scale))).Push(gtx.Ops)
	return func() {
		grow.Pop()
		fade.Pop()
	}
}
