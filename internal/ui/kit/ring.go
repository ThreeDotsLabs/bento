package kit

import (
	"image"
	"image/color"
	"math"
	"time"

	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	RingWidth   unit.Dp = 2
	RingTextGap unit.Dp = 4
)

const (
	RingArrive             = 120 * time.Millisecond
	RingArriveFrom unit.Dp = 4
)

var StillFrames bool

const RingBesideGap unit.Dp = 8

const RingPill = -1

const RingButton = -2

func RingInk() color.NRGBA {
	c := theme.Accent
	switch {
	case theme.MoreContrast():
	case theme.Current() == theme.Light:
		c.A = 224
	default:
		c.A = 128
	}
	return c
}

func RingInkOn(ground color.NRGBA) color.NRGBA {
	ink := RingInk()
	a := float64(ink.A) / 255
	over := func(g, c uint8) uint8 {
		return fromLinear(toLinear(g)*(1-a) + toLinear(c)*a)
	}
	return color.NRGBA{R: over(ground.R, ink.R), G: over(ground.G, ink.G), B: over(ground.B, ink.B), A: 0xff}
}

func toLinear(v uint8) float64 {
	c := float64(v) / 255
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func fromLinear(l float64) uint8 {
	c := l * 12.92
	if l > 0.0031308 {
		c = 1.055*math.Pow(l, 1/2.4) - 0.055
	}
	return uint8(min(max(c, 0), 1)*255 + 0.5)
}

func (u *Kit) Ringed(gtx layout.Context, tag event.Tag, r int, w layout.Widget) layout.Dimensions {
	dims := w(gtx)
	if r == RingPill {
		r = dims.Size.Y / 2
	}
	if r == RingButton {
		r = ButtonCorner(gtx, dims.Size.Y)
	}
	u.noteRinged(tag)
	if gtx.Source.Focused(tag) {
		u.Ring(gtx, tag, image.Rectangle{Max: dims.Size}, r)
	}
	return dims
}

func (u *Kit) RingedInside(gtx layout.Context, tag event.Tag, r int, w layout.Widget) layout.Dimensions {
	dims := w(gtx)
	u.noteRinged(tag)
	if gtx.Source.Focused(tag) {
		u.ringsAsked++
		rect := image.Rectangle{Max: dims.Size}
		if on, _ := gtx.Values[PictureKey].(bool); on {
			u.ringInside(gtx, tag, rect, r, true)
			return dims
		}
		m := op.Record(gtx.Ops)
		u.ringInside(gtx, tag, rect, r, true)
		op.Defer(gtx.Ops, m.Stop())
	}
	return dims
}

func (u *Kit) RingedLine(gtx layout.Context, tag event.Tag, w layout.Widget) layout.Dimensions {
	dims := w(gtx)
	u.RingLine(gtx, tag, dims.Size)
	return dims
}

func (u *Kit) RingLine(gtx layout.Context, tag event.Tag, size image.Point) {
	u.noteRinged(tag)
	if gtx.Source.Focused(tag) {
		u.Ring(gtx, tag, image.Rectangle{Max: size}.Inset(-gtx.Dp(RingTextGap)), ButtonRadius(gtx))
	}
}

func (u *Kit) RingAround(gtx layout.Context, tag event.Tag, size image.Point, r int) {
	u.noteRinged(tag)
	if gtx.Source.Focused(tag) {
		u.Ring(gtx, tag, image.Rectangle{Max: size}, r)
	}
}

func (u *Kit) RingedRow(gtx layout.Context, tag event.Tag, filled bool, w layout.Widget) layout.Dimensions {
	dims := w(gtx)
	u.noteRinged(tag)
	u.noteRow(tag)
	switch {
	case !gtx.Source.Focused(tag):
	case filled:
		u.RowFilled()
		u.fillsFocused++
	default:
		r := image.Rectangle{Max: dims.Size}
		r.Min.X, r.Max.X = gtx.Dp(theme.PadSmall), dims.Size.X-gtx.Dp(theme.PadSmall)
		u.RingInside(gtx, tag, r, ButtonRadius(gtx))
	}
	return dims
}

func (u *Kit) KeyedRow(gtx layout.Context, keyed bool, r int, w layout.Widget) layout.Dimensions {
	if !keyed {
		return w(gtx)
	}
	m := op.Record(gtx.Ops)
	dims := w(gtx)
	call := m.Stop()
	FillRoundRectAt(gtx, image.Rectangle{Max: dims.Size}, theme.Selected, r)
	call.Add(gtx.Ops)
	u.RowFilled()
	return dims
}

func (u *Kit) RowFilled() {
	u.ringsAsked++
	u.Strokes.RowFills++
}

func (u *Kit) Ring(gtx layout.Context, key event.Tag, rect image.Rectangle, r int) {
	u.ringsAsked++
	if on, _ := gtx.Values[PictureKey].(bool); on {
		u.RingHere(gtx, key, rect, r)
		return
	}
	m := op.Record(gtx.Ops)
	u.RingHere(gtx, key, rect, r)
	op.Defer(gtx.Ops, m.Stop())
}

func (u *Kit) RingHere(gtx layout.Context, key event.Tag, rect image.Rectangle, r int) {
	t := ringPx(gtx)
	u.Strokes.Rings++
	out, ink := u.ringComing(gtx, key)
	u.Strokes.Band(gtx, rect.Inset(-t-out), r+t+out, t, ink)
}

func (u *Kit) RingInside(gtx layout.Context, key event.Tag, rect image.Rectangle, r int) {
	u.ringInside(gtx, key, rect, r, false)
}

func (u *Kit) ringInside(gtx layout.Context, key event.Tag, rect image.Rectangle, r int, free bool) {
	u.Strokes.Rings++
	out, ink := u.ringComing(gtx, key)
	if !free {
		out = 0
	}
	u.Strokes.Band(gtx, rect.Inset(-out), r+out, ringPx(gtx), ink)
}

type ringArrival struct {
	key   event.Tag
	since time.Time
	frame uint64
}

func (u *Kit) ringComing(gtx layout.Context, key event.Tag) (out int, ink color.NRGBA) {
	ink = RingInk()
	if on, _ := gtx.Values[PictureKey].(bool); on || u.RingStill || StillFrames {
		return 0, ink
	}
	now := u.Strokes.Frame
	var at *ringArrival
	free := -1
	for i := range u.ringLive {
		a := &u.ringLive[i]
		stale := a.frame+1 < now
		switch {
		case a.key == key:
			at = a
			if stale {
				a.since = gtx.Now
			}
		case stale:
			a.key = nil
			if free < 0 {
				free = i
			}
		}
	}
	if at == nil {
		if free < 0 {
			u.ringLive = append(u.ringLive, ringArrival{})
			free = len(u.ringLive) - 1
		}
		at = &u.ringLive[free]
		at.key, at.since = key, gtx.Now
	}
	at.frame = now
	t := gtx.Now.Sub(at.since)
	if t < 0 || t >= RingArrive {
		return 0, ink
	}
	u.WakeAt(gtx.Now)
	rest := 1 - float32(t)/float32(RingArrive)
	rest *= rest * rest
	ink.A = uint8(float32(ink.A) * (3 - 2*rest) / 3)
	return int(rest*float32(gtx.Dp(RingArriveFrom)) + 0.5), ink
}

func ringPx(gtx layout.Context) int { return max(1, gtx.Dp(RingWidth)) }

func (u *Kit) KeyboardHere() { u.ringsAsked++ }

func (u *Kit) BeginRingCatch() int {
	u.catching++
	return len(u.rung)
}

func (u *Kit) EndRingCatch(from int) (first event.Tag, n int) {
	u.catching--
	if n = len(u.rung) - from; n > 0 {
		first = u.rung[from]
	}
	clear(u.rung[from:])
	u.rung = u.rung[:from]
	return first, n
}

func (u *Kit) noteRinged(tag event.Tag) {
	if u.catching > 0 {
		u.rung = append(u.rung, tag)
	}
}
