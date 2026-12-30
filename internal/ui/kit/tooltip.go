package kit

import (
	"image"
	"slices"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
)

const TooltipDelay = 500 * time.Millisecond

const TooltipGrace = 400 * time.Millisecond

const TooltipWarm = 600 * time.Millisecond

type Tooltip struct {
	Tag      int
	Hovering bool
	Since    time.Time
	Pos      f32.Point
	moved    bool
	frame    uint64
	row      int
	Sticky   bool
	Box      int
	InBox    bool
	LeftAt   time.Time
	Aiming   bool
	AimRow   int
	AimAt    time.Time
	ring     ringTip
	Pinned   bool
	pinAt    time.Time
	pinTag   int
}

func (t *Tooltip) Follow(gtx layout.Context, shown, under int, same bool) int {
	scrolled := under != t.row && !t.moved
	t.row = under
	if scrolled && !same && !t.Pinned {
		t.dismiss()
		t.Aiming = false
		return under
	}
	if same || !t.Showing(gtx.Now) {
		t.Aiming = false
		return under
	}
	if !t.Aiming || t.AimRow != under {
		t.Aiming, t.AimRow, t.AimAt = true, under, gtx.Now
	}
	if due := t.AimAt.Add(SubmenuAim); gtx.Now.Before(due) {
		gtx.Execute(op.InvalidateCmd{At: due})
		return shown
	}
	t.Aiming = false
	return under
}

func (t *Tooltip) Showing(now time.Time) bool {
	return t.pointerShowing(now) || t.RingShowing(now)
}

func (t *Tooltip) pointerShowing(now time.Time) bool {
	if t.Pinned {
		return true
	}
	grace := t.Sticky && !t.LeftAt.IsZero() && now.Sub(t.LeftAt) < TooltipGrace
	return (t.Hovering || t.InBox || grace) && !now.Before(t.Since.Add(TooltipDelay))
}

func (u *Kit) HoverArea(gtx layout.Context, t *Tooltip, w layout.Widget) layout.Dimensions {
	pressed, here := u.pinPressed(gtx, t), false
	t.moved = false
	if t.frame = u.Strokes.Frame; u.Away {
		u.tipsBack, u.tipsBackKnown = true, false
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &t.Tag, Kinds: pointer.Enter | pointer.Leave | pointer.Move | pointer.Press | pointer.Cancel})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Enter:
			t.Hovering = false
		case pointer.Move:
			if !u.movedOver(gtx, &t.Tag, e) {
				break
			}
			t.moved = true
			if !t.Hovering && !t.pointerShowing(gtx.Now) {
				t.Since = gtx.Now
				switch {
				case u.AimedAt(t, gtx.Now):
					t.Since = gtx.Now.Add(SubmenuAim - TooltipDelay)
				case gtx.Now.Before(u.TipWarmUntil):
					t.Since = gtx.Now.Add(-TooltipDelay)
				}
			}
			t.Hovering, t.LeftAt = true, time.Time{}
			u.hovers(t)
			t.Pos = e.Position
		case pointer.Leave:
			up := t.pointerShowing(gtx.Now)
			t.Hovering = false
			if t.Sticky && up {
				t.LeftAt = gtx.Now
				gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(TooltipGrace)})
			}
		default:
			t.Hovering, t.LeftAt = false, time.Time{}
			here = here || e.Kind == pointer.Press
		}
	}
	if pressed && !here && !t.InBox {
		u.unpin(t)
		t.dismiss()
	}
	if u.Away && !t.Pinned {
		t.Hovering, t.InBox, t.LeftAt = false, false, time.Time{}
	}
	macro := op.Record(gtx.Ops)
	dims := w(gtx)
	call := macro.Stop()
	u.noteRing(gtx, t)
	defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &t.Tag)
	call.Add(gtx.Ops)
	if t.Hovering && !t.pointerShowing(gtx.Now) {
		gtx.Execute(op.InvalidateCmd{At: t.Since.Add(TooltipDelay)})
	}
	if t.Hovering && t.pointerShowing(gtx.Now) && u.StickyTip != nil && u.StickyTip != t {
		u.StickyTip.LeftAt, u.StickyTip.InBox = time.Time{}, false
		u.unpin(u.StickyTip)
		u.StickyTip = nil
	}
	u.hoverTip = nil
	if t.pointerShowing(gtx.Now) {
		u.hoverTip = t
	}
	return dims
}

func (u *Kit) movedOver(gtx layout.Context, tag event.Tag, e pointer.Event) bool {
	if e.Still || !u.tipsBack {
		return !e.Still
	}
	origin, _ := gtx.Source.Origin(tag)
	at := origin.Add(e.Position)
	if !u.tipsBackKnown {
		u.tipsBackAt, u.tipsBackKnown = at, true
	}
	if at == u.tipsBackAt {
		return false
	}
	u.tipsBack = false
	return true
}

func (u *Kit) hovers(t *Tooltip) {
	if !slices.Contains(u.hovered, t) {
		u.hovered = append(u.hovered, t)
	}
}

func (u *Kit) endHovers() {
	u.hovered = slices.DeleteFunc(u.hovered, func(t *Tooltip) bool {
		if t.frame != u.Strokes.Frame {
			t.Hovering, t.InBox = false, false
		}
		return !t.Hovering && !t.InBox
	})
}

func (u *Kit) AimedAt(t *Tooltip, now time.Time) bool {
	o := u.StickyTip
	return o != nil && o != t && !o.Hovering && o.Showing(now)
}

type TooltipPlace int

const (
	TipAbove TooltipPlace = iota
	TipRight
	TipBelow
	TipBelowEnd
	TipLeft
	TipOverPointer
)

func (u *Kit) TooltipBox(gtx layout.Context, id string, anchor image.Point, place TooltipPlace, width unit.Dp, content layout.Widget) {
	if u.Quiet {
		return
	}
	byRing, byRow := u.ringTipNow, u.ringTipRow
	u.ringTipNow = nil
	byPointer := u.hoverTip
	u.hoverTip = nil
	if byRing == nil && byPointer != nil && !u.pointerTakes(gtx, byPointer) {
		return
	}
	if byRing == nil {
		u.TipWarmUntil = gtx.Now.Add(TooltipWarm)
	}
	measure := op.Record(gtx.Ops)
	mgtx := gtx
	mgtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(width), gtx.Dp(600))}
	dims := u.Surface(mgtx, SurfaceTip, u.Area(id, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(8).Layout(gtx, content)
	}))
	box := measure.Stop()
	if byRing != nil {
		u.ringTipBox(gtx, byRing, byRow, anchor, place, dims.Size, box)
		return
	}

	pos, placed := u.TipProbeAt(gtx, id, anchor)
	at := op.Record(gtx.Ops)
	off := tipOffset(place, anchor, dims.Size, gtx.Dp(6))
	if place == TipOverPointer {
		x := anchor.X / 2
		if placed {
			x = int(pos.X + 0.5)
		}
		off = image.Pt(x-dims.Size.X/2, -dims.Size.Y-gtx.Dp(6))
	}
	if placed && u.WinSize.X > 0 {
		origin := u.PointerAt.Sub(pos).Round()
		off = KeepInWindow(off, origin, dims.Size, anchor, place, u.WinSize, gtx.Dp(6))
	}
	if byPointer != nil {
		var clear bool
		if off, clear = u.offBalloons(gtx, byPointer, off, dims.Size, anchor, gtx.Dp(6)); !clear {
			at.Stop()
			return
		}
	}
	op.Offset(off).Add(gtx.Ops)
	box.Add(gtx.Ops)
	Defer(gtx, at.Stop())
}

func (u *Kit) offBalloons(gtx layout.Context, t *Tooltip, off, size, anchor image.Point, gap int) (image.Point, bool) {
	at, known := gtx.Source.Origin(&t.Tag)
	if !known || len(u.TipsOff) == 0 {
		return off, true
	}
	origin := at.Round()
	box := image.Rectangle{Max: size}.Add(origin).Add(off)
	widget := image.Rectangle{Max: anchor}.Add(origin)
	var balloons image.Rectangle
	under := false
	for _, r := range u.TipsOff {
		if widget.Overlaps(r) {
			return off, true
		}
		balloons, under = balloons.Union(r), under || box.Overlaps(r)
	}
	if !under {
		return off, true
	}
	if widget.Min.Y < balloons.Max.Y && widget.Max.Y > balloons.Min.Y {
		return off, false
	}
	win := image.Rectangle{Max: u.WinSize}
	for _, to := range []image.Point{
		{X: balloons.Min.X - gap - size.X, Y: box.Min.Y},
		{X: box.Min.X, Y: min(balloons.Min.Y, widget.Min.Y) - gap - size.Y},
		{X: box.Min.X, Y: balloons.Max.Y + gap},
	} {
		if r := (image.Rectangle{Max: size}).Add(to); r.In(win) && !r.Overlaps(widget) {
			return to.Sub(origin), true
		}
	}
	return off, false
}

type TipProbe struct {
	Tags  [2]int
	At    int
	Id    string
	Pos   f32.Point
	Known bool
}

func (u *Kit) TipProbeAt(gtx layout.Context, id string, anchor image.Point) (f32.Point, bool) {
	p := &u.TipProbe
	if p.Id != id {
		p.Id, p.Known, p.At = id, false, 1-p.At
	}
	tag := &p.Tags[p.At]
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: tag, Kinds: pointer.Enter | pointer.Move})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			p.Pos, p.Known = e.Position, true
		}
	}
	pass := pointer.PassOp{}.Push(gtx.Ops)
	area := clip.Rect{Max: anchor}.Push(gtx.Ops)
	event.Op(gtx.Ops, tag)
	area.Pop()
	pass.Pop()
	return p.Pos, p.Known
}

func KeepInWindow(off, origin, size, anchor image.Point, place TooltipPlace, win image.Point, gap int) image.Point {
	crosses := func(off image.Point) bool {
		x := origin.X + off.X
		return x < gap || x+size.X > win.X-gap
	}
	if (place == TipRight || place == TipLeft) && crosses(off) {
		off = image.Pt(anchor.X-size.X, anchor.Y+gap)
	}
	if x := origin.X + off.X; x+size.X > win.X-gap {
		off.X -= x + size.X - (win.X - gap)
	}
	if x := origin.X + off.X; x < gap {
		off.X += gap - x
	}
	if y := origin.Y + off.Y; y+size.Y > win.Y-gap {
		off.Y = -size.Y - gap
		if y := origin.Y + off.Y; y < gap {
			off.Y += gap - y
		}
	}
	return off
}

func (u *Kit) StickyTooltipBox(gtx layout.Context, t *Tooltip, id string, anchor image.Point, place TooltipPlace, width unit.Dp, content layout.Widget) {
	t.Sticky = true
	u.StickyTip = t
	if t.pointerShowing(gtx.Now) {
		u.hoverTip = t
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &t.Box, Kinds: pointer.Enter | pointer.Leave | pointer.Move | pointer.Cancel})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			switch e.Kind {
			case pointer.Enter, pointer.Move:
				t.InBox = true
				u.hovers(t)
			default:
				t.InBox = false
				t.LeftAt = gtx.Now
				gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(TooltipGrace)})
			}
		}
	}
	u.TooltipBox(gtx, id, anchor, place, width, func(gtx layout.Context) layout.Dimensions {
		m := op.Record(gtx.Ops)
		dims := content(gtx)
		call := m.Stop()
		pad := gtx.Dp(8)
		area := clip.Rect{Min: image.Pt(-pad, -pad), Max: dims.Size.Add(image.Pt(pad, pad))}.Push(gtx.Ops)
		event.Op(gtx.Ops, &t.Box)
		call.Add(gtx.Ops)
		area.Pop()
		return dims
	})
	u.pinListen(gtx, t)
}
