package kit

import (
	"image"
	"slices"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

const (
	TooltipRingRest = time.Second
	TooltipFadeIn   = 100 * time.Millisecond
)

type ringTip struct {
	on    bool
	frame uint64
	since time.Time
	keys  uint64
	out   bool
	at    image.Rectangle
	row   bool
	held  bool
}

func (u *Kit) KeyRowTip(t *Tooltip, keyed bool) { t.ring.row = keyed }

func (u *Kit) KeyRowArea(gtx layout.Context, t *Tooltip, keyed bool, w layout.Widget) layout.Dimensions {
	macro := op.Record(gtx.Ops)
	dims := w(gtx)
	call := macro.Stop()
	t.ring.row = keyed
	u.noteRing(gtx, t)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &t.Tag)
	area.Pop()
	pass.Pop()
	call.Add(gtx.Ops)
	return dims
}

func (t *Tooltip) RingShowing(now time.Time) bool {
	r := &t.ring
	return r.on && !r.out && !r.held && !now.Before(r.since.Add(TooltipRingRest))
}

func (u *Kit) noteRing(gtx layout.Context, t *Tooltip) {
	if !gtx.Source.Enabled() {
		return
	}
	r := &t.ring
	r.held = false
	frame := u.Strokes.Frame
	keys := gtx.Source.KeyPresses()
	if keys != u.keysSeen {
		u.keysSeen, u.keyFrame, u.keyEver = keys, frame, true
	}
	row := r.row && !u.Away
	r.row = false
	var at image.Rectangle
	switch {
	case u.ringOn(gtx, t):
		at, row = u.tipFocus, false
	case row:
	default:
		r.on = false
		if u.ringTipNow == t {
			u.ringTipNow = nil
		}
		return
	}
	if !r.on || r.frame+1 < frame || r.at != at {
		r.since, r.keys, r.out, r.at = gtx.Now, keys, false, at
		if row && !(u.keyEver && u.keyFrame+2 >= frame) {
			r.out = true
		}
	}
	r.on, r.frame = true, frame
	if keys != r.keys {
		r.out = true
	}
	u.ringTipNow = nil
	if r.out {
		return
	}
	u.RingTipLive = true
	if due := r.since.Add(TooltipRingRest); gtx.Now.Before(due) {
		u.WakeAt(due)
		return
	}
	if !t.pointerShowing(gtx.Now) && u.ringTakes(gtx, t) {
		u.ringTipNow, u.ringTipRow = t, row
	}
}

func (u *Kit) ringOn(gtx layout.Context, t *Tooltip) bool {
	if u.RingsLast == 0 && u.Strokes.Rings == 0 && u.fillsFocused == 0 || u.Away {
		return false
	}
	if u.tipFocusFrame != u.Strokes.Frame || u.Strokes.Frame == 0 {
		u.tipFocusFrame = u.Strokes.Frame
		_, u.tipFocus, u.tipFocused = gtx.Source.Focus()
	}
	if !u.tipFocused || u.tipFocus.Empty() {
		return false
	}
	_, area, ok := gtx.Source.Shown(&t.Tag)
	return ok && u.tipFocus.In(area)
}

func (u *Kit) EndTipFrame(gtx layout.Context) {
	u.endHovers()
	marks := u.Strokes.Rings + u.fillsFocused
	u.fillsFocused = 0
	if u.RingsLast == 0 && marks > 0 {
		u.WakeAt(gtx.Now)
	}
	u.RingsLast = marks
}

func (u *Kit) ringTipBox(gtx layout.Context, t *Tooltip, row bool, anchor image.Point, place TooltipPlace, size image.Point, box op.CallOp) {
	gap := gtx.Dp(6)
	off, ok := tipOffset(place, anchor, size, gap), true
	if o, known := gtx.Source.Origin(&t.Tag); known && u.WinSize.X > 0 {
		off, ok = u.ringTipPlace(gtx, o.Round(), row, anchor, place, size, gap)
	}
	if ok {
		off, ok = u.offBalloons(gtx, t, off, size, anchor, gap)
	}
	if !ok {
		return
	}
	at := op.Record(gtx.Ops)
	op.Offset(off).Add(gtx.Ops)
	still, _ := gtx.Values[PictureKey].(bool)
	if shown := gtx.Now.Sub(t.ring.since.Add(TooltipRingRest)); shown < TooltipFadeIn && !still && !u.RingStill && !StillFrames {
		fade := paint.PushOpacity(gtx.Ops, max(float32(shown)/float32(TooltipFadeIn), 0.1))
		box.Add(gtx.Ops)
		fade.Pop()
		u.WakeAt(gtx.Now)
	} else {
		box.Add(gtx.Ops)
	}
	Defer(gtx, at.Stop())
}

var ringTipPlaces = [...]TooltipPlace{TipAbove, TipBelow, TipRight, TipLeft, TipBelowEnd}

func (u *Kit) ringTipPlace(gtx layout.Context, origin image.Point, row bool, anchor image.Point, place TooltipPlace, size image.Point, gap int) (image.Point, bool) {
	win := image.Rectangle{Max: u.WinSize}
	here := image.Rectangle{Min: origin, Max: origin.Add(anchor)}
	var next image.Rectangle
	hasNext := row
	if row {
		next = image.Rectangle{Min: here.Min.Sub(image.Pt(0, anchor.Y)), Max: here.Max.Add(image.Pt(0, anchor.Y))}
	} else if next, hasNext = u.nextStopArea(gtx); hasNext && here.In(next) {
		hasNext = false
	}
	try := func(p TooltipPlace) (image.Point, bool) {
		off := KeepInWindow(tipOffset(p, anchor, size, gap), origin, size, anchor, p, u.WinSize, gap)
		r := image.Rectangle{Min: origin.Add(off), Max: origin.Add(off).Add(size)}
		return off, r.In(win) && !r.Overlaps(here) && !(hasNext && r.Overlaps(next))
	}
	if off, ok := try(place); ok {
		return off, true
	}
	for _, p := range ringTipPlaces {
		if p == place {
			continue
		}
		if off, ok := try(p); ok {
			return off, true
		}
	}
	return image.Point{}, false
}

func tipOffset(place TooltipPlace, anchor, size image.Point, gap int) image.Point {
	switch place {
	case TipRight:
		return image.Pt(anchor.X+gap, 0)
	case TipBelow:
		return image.Pt(0, anchor.Y+gap)
	case TipBelowEnd:
		return image.Pt(anchor.X-size.X, anchor.Y+gap)
	case TipLeft:
		return image.Pt(-size.X-gap, 0)
	}
	return image.Pt(anchor.X-size.X, -size.Y-gap)
}

func (u *Kit) nextStopArea(gtx layout.Context) (image.Rectangle, bool) {
	u.tipOrder = gtx.Source.FocusOrder(u.tipOrder[:0])
	order := u.tipOrder
	now := focusedOf(gtx, order)
	if now == nil {
		return image.Rectangle{}, false
	}
	var next event.Tag
	if len(u.DrawnScopes) > 0 {
		if stops, _, ok := u.TabStops(u.DrawnScopes, order); ok {
			next, _ = neighbour(stops, now, false)
		}
	}
	if next == nil {
		at := slices.Index(order, now)
		for i := 1; i < len(order); i++ {
			t := order[(at+i)%len(order)]
			if u.marks[t] || u.notChosenSet[t] {
				continue
			}
			if shown, _, ok := gtx.Source.Shown(t); ok && !shown.Empty() {
				next = t
				break
			}
		}
	}
	if next == nil || next == now {
		return image.Rectangle{}, false
	}
	shown, _, ok := gtx.Source.Shown(next)
	return shown, ok && !shown.Empty()
}
