package ui

import (
	"image"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	feedbackMargin unit.Dp = 8
	feedbackRight  unit.Dp = 44
	feedbackBelow  unit.Dp = 10
)

const feedbackDoubleClick = 400 * time.Millisecond

const feedbackSlop unit.Dp = 5

type feedbackFrame struct {
	placed  bool
	x, y    float32
	drawn   image.Rectangle
	head    byte
	drag    feedbackDrag
	pressed time.Time
}

type feedbackDrag struct {
	on, live, deaf bool
	from           f32.Point
	shown          image.Rectangle
	placed         bool
	x, y           float32
}

func (f *feedbackFrame) place(gtx layout.Context, room image.Point, w, h int) image.Rectangle {
	m := gtx.Dp(feedbackMargin)
	h = min(h, max(room.Y-2*m, 1))
	var r image.Rectangle
	if f.placed {
		s := scaleOf(gtx)
		x, y := int(math.Round(float64(f.x*s))), int(math.Round(float64(f.y*s)))
		r = image.Rect(x, y, x+w, y+h)
	} else {
		top := gtx.Dp(theme.TitleBarHeight) + gtx.Dp(feedbackBelow)
		r = image.Rect(room.X-w-gtx.Dp(feedbackRight), top, room.X-gtx.Dp(feedbackRight), top+h)
	}
	return feedbackPushIn(r, room, m)
}

func feedbackPushIn(r image.Rectangle, room image.Point, m int) image.Rectangle {
	dx := min(room.X-m-r.Max.X, 0)
	dy := min(room.Y-m-r.Max.Y, 0)
	r = r.Add(image.Pt(dx, dy))
	return r.Add(image.Pt(max(m-r.Min.X, 0), max(m-r.Min.Y, 0)))
}

func scaleOf(gtx layout.Context) float32 {
	if gtx.Metric.PxPerDp <= 0 {
		return 1
	}
	return gtx.Metric.PxPerDp
}

func (f *feedbackFrame) headArea(gtx layout.Context, size image.Point) {
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	pointer.CursorGrab.Add(gtx.Ops)
	event.Op(gtx.Ops, &f.head)
}

func (f *feedbackFrame) input(gtx layout.Context) {
	s := scaleOf(gtx)
	origin := f32.Pt(float32(f.drawn.Min.X), float32(f.drawn.Min.Y))
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &f.head, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			return
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		at := e.Position.Add(origin)
		d := &f.drag
		switch e.Kind {
		case pointer.Press:
			if e.Buttons != pointer.ButtonPrimary {
				continue
			}
			if !f.pressed.IsZero() && gtx.Now.Sub(f.pressed) < feedbackDoubleClick {
				f.placed, f.pressed = false, time.Time{}
				*d = feedbackDrag{}
				continue
			}
			f.pressed = gtx.Now
			*d = feedbackDrag{on: true, from: at, shown: f.drawn, placed: f.placed, x: f.x, y: f.y}
		case pointer.Drag:
			if !d.on || d.deaf {
				continue
			}
			delta := at.Sub(d.from)
			if !d.live && math.Hypot(float64(delta.X), float64(delta.Y)) < float64(gtx.Dp(feedbackSlop)) {
				continue
			}
			d.live = true
			f.placed = true
			f.x = float32(d.shown.Min.X)/s + delta.X/s
			f.y = float32(d.shown.Min.Y)/s + delta.Y/s
		case pointer.Release, pointer.Cancel:
			*d = feedbackDrag{}
		}
	}
}

func (f *feedbackFrame) cancel() bool {
	d := &f.drag
	if !d.on || !d.live || d.deaf {
		return false
	}
	f.placed, f.x, f.y = d.placed, d.x, d.y
	d.deaf = true
	return true
}
