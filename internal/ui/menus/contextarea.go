package menus

import (
	"image"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
)

type contextArea struct {
	lastUpdate       time.Time
	position         f32.Point
	dims             layout.Dimensions
	active           bool
	startedActive    bool
	justActivated    bool
	justDismissed    bool
	holdRelease      bool
	Activation       pointer.Buttons
	AbsolutePosition bool
	PositionHint     layout.Direction
	pressAt          f32.Point
	byPress          bool
	pressNew         bool
	Keep             interface {
		keep(pos, size image.Point) image.Point
	}
}

func (r *contextArea) Update(gtx layout.Context) {
	if gtx.Now == r.lastUpdate {
		return
	}
	r.lastUpdate = gtx.Now
	if r.Activation == 0 {
		r.Activation = pointer.ButtonSecondary
	}
	suppressionTag := &r.active
	dismissTag := &r.dims

	r.startedActive = r.active
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target: r,
			Kinds:  pointer.Press | pointer.Release,
		})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		if r.active {
			if e.Buttons.Contain(pointer.ButtonPrimary) {
				clickPos := e.Position.Sub(r.position)
				min := f32.Point{}
				max := f32.Point{
					X: float32(r.dims.Size.X),
					Y: float32(r.dims.Size.Y),
				}
				if !(clickPos.X > min.X && clickPos.Y > min.Y && clickPos.X < max.X && clickPos.Y < max.Y) {
					r.Dismiss()
				}
			}
		}
		if e.Buttons.Contain(r.Activation) && e.Kind == pointer.Press {
			r.active = true
			r.justActivated = true
			r.pressAt, r.byPress, r.pressNew = e.Position, true, true
			if !r.AbsolutePosition {
				r.position = e.Position
			}
		}
	}

	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target: suppressionTag,
			Kinds:  pointer.Press,
		})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		if e.Kind == pointer.Press {
			r.Dismiss()
		}
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target: dismissTag,
			Kinds:  pointer.Release,
		})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		if e.Kind == pointer.Release && !r.holdRelease {
			r.Dismiss()
		}
	}
	r.holdRelease = false
}

func (r *contextArea) Layout(gtx layout.Context, w layout.Widget) layout.Dimensions {
	r.Update(gtx)
	suppressionTag := &r.active
	dismissTag := &r.dims
	dims := layout.Dimensions{Size: gtx.Constraints.Min}

	var contextual op.CallOp
	if r.active || r.startedActive {
		contextual = func() op.CallOp {
			macro := op.Record(gtx.Ops)
			r.dims = w(gtx)
			return macro.Stop()
		}()
	}

	if r.active {
		if int(r.position.X)+r.dims.Size.X > dims.Size.X {
			if newX := int(r.position.X) - r.dims.Size.X; newX < 0 {
				switch r.PositionHint {
				case layout.E, layout.NE, layout.SE:
					r.position.X = float32(dims.Size.X - r.dims.Size.X)
				case layout.W, layout.NW, layout.SW:
					r.position.X = 0
				}
			} else {
				r.position.X = float32(newX)
			}
		}
		if int(r.position.Y)+r.dims.Size.Y > dims.Size.Y {
			if newY := int(r.position.Y) - r.dims.Size.Y; newY < 0 {
				switch r.PositionHint {
				case layout.S, layout.SE, layout.SW:
					r.position.Y = float32(dims.Size.Y - r.dims.Size.Y)
				case layout.N, layout.NE, layout.NW:
					r.position.Y = 0
				}
			} else {
				r.position.Y = float32(newY)
			}
		}
		suppressionScrim := func() op.CallOp {
			macro2 := op.Record(gtx.Ops)
			pr := clip.Rect(image.Rectangle{Min: image.Point{-1e6, -1e6}, Max: image.Point{1e6, 1e6}})
			stack := pr.Push(gtx.Ops)
			event.Op(gtx.Ops, suppressionTag)
			stack.Pop()
			return macro2.Stop()
		}()
		kit.Defer(gtx, suppressionScrim)

		pos := image.Point{
			X: int(math.Round(float64(r.position.X))),
			Y: int(math.Round(float64(r.position.Y))),
		}
		if r.Keep != nil {
			pos = r.Keep.keep(pos, r.dims.Size)
		}
		macro := op.Record(gtx.Ops)
		op.Offset(pos).Add(gtx.Ops)
		contextual.Add(gtx.Ops)

		pt := pointer.PassOp{}.Push(gtx.Ops)
		stack := clip.Rect(image.Rectangle{Max: r.dims.Size}).Push(gtx.Ops)
		event.Op(gtx.Ops, dismissTag)

		stack.Pop()
		pt.Pop()
		contextual = macro.Stop()
		kit.Defer(gtx, contextual)
	}

	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	defer clip.Rect(image.Rectangle{Max: gtx.Constraints.Min}).Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, r)

	return dims
}

func (r *contextArea) Dismiss() {
	r.active = false
	r.justDismissed = true
}

func (r contextArea) Active() bool {
	return r.active
}

func (r *contextArea) Activated() bool {
	defer func() {
		r.justActivated = false
	}()
	return r.justActivated
}

func (r *contextArea) Dismissed() bool {
	defer func() {
		r.justDismissed = false
	}()
	return r.justDismissed
}

func (r *contextArea) Open() {
	r.active, r.justActivated = true, true
	r.position = f32.Point{}
	r.byPress, r.pressNew = false, false
}
