package ui

import (
	"image"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
)

const tooltipDelay = 500 * time.Millisecond

const tooltipGrace = 400 * time.Millisecond

const tooltipWarm = 600 * time.Millisecond

type tooltip struct {
	tag      int
	hovering bool
	since    time.Time
	pos      f32.Point
	sticky   bool
	box      int
	inBox    bool
	leftAt   time.Time
	aiming   bool
	aimRow   int
	aimAt    time.Time
}

func (t *tooltip) follow(gtx layout.Context, shown, under int, same bool) int {
	if same || !t.showing(gtx.Now) {
		t.aiming = false
		return under
	}
	if !t.aiming || t.aimRow != under {
		t.aiming, t.aimRow, t.aimAt = true, under, gtx.Now
	}
	if due := t.aimAt.Add(submenuAim); gtx.Now.Before(due) {
		gtx.Execute(op.InvalidateCmd{At: due})
		return shown
	}
	t.aiming = false
	return under
}

func (t *tooltip) showing(now time.Time) bool {
	grace := t.sticky && !t.leftAt.IsZero() && now.Sub(t.leftAt) < tooltipGrace
	return (t.hovering || t.inBox || grace) && !now.Before(t.since.Add(tooltipDelay))
}

func (u *UI) hoverArea(gtx layout.Context, t *tooltip, w layout.Widget) layout.Dimensions {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &t.tag, Kinds: pointer.Enter | pointer.Leave | pointer.Move | pointer.Press | pointer.Cancel})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Enter, pointer.Move:
			if !t.hovering && !t.showing(gtx.Now) {
				t.since = gtx.Now
				switch {
				case u.aimedAt(t, gtx.Now):
					t.since = gtx.Now.Add(submenuAim - tooltipDelay)
				case gtx.Now.Before(u.tipWarmUntil):
					t.since = gtx.Now.Add(-tooltipDelay)
				}
			}
			t.hovering, t.leftAt = true, time.Time{}
			t.pos = e.Position
		case pointer.Leave:
			up := t.showing(gtx.Now)
			t.hovering = false
			if t.sticky && up {
				t.leftAt = gtx.Now
				gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(tooltipGrace)})
			}
		default:
			t.hovering, t.leftAt = false, time.Time{}
		}
	}
	macro := op.Record(gtx.Ops)
	dims := w(gtx)
	call := macro.Stop()
	defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &t.tag)
	call.Add(gtx.Ops)
	if t.hovering && !t.showing(gtx.Now) {
		gtx.Execute(op.InvalidateCmd{At: t.since.Add(tooltipDelay)})
	}
	if t.hovering && t.showing(gtx.Now) && u.stickyTip != nil && u.stickyTip != t {
		u.stickyTip.leftAt, u.stickyTip.inBox = time.Time{}, false
		u.stickyTip = nil
	}
	return dims
}

func (u *UI) aimedAt(t *tooltip, now time.Time) bool {
	o := u.stickyTip
	return o != nil && o != t && !o.hovering && o.showing(now)
}

type tooltipPlace int

const (
	tipAbove tooltipPlace = iota
	tipRight
	tipBelow
	tipBelowEnd
	tipLeft
)

func (u *UI) tooltipBox(gtx layout.Context, id string, anchor image.Point, place tooltipPlace, width unit.Dp, content layout.Widget) {
	if u.quiet {
		return
	}
	u.tipWarmUntil = gtx.Now.Add(tooltipWarm)
	measure := op.Record(gtx.Ops)
	mgtx := gtx
	mgtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(width), gtx.Dp(600))}
	dims := u.surface(mgtx, 4, u.area(id, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(8).Layout(gtx, content)
	}))
	box := measure.Stop()

	pos, placed := u.tipProbeAt(gtx, id, anchor)
	at := op.Record(gtx.Ops)
	off := image.Pt(anchor.X-dims.Size.X, -dims.Size.Y-gtx.Dp(6))
	switch place {
	case tipRight:
		off = image.Pt(anchor.X+gtx.Dp(6), 0)
	case tipBelow:
		off = image.Pt(0, anchor.Y+gtx.Dp(6))
	case tipBelowEnd:
		off = image.Pt(anchor.X-dims.Size.X, anchor.Y+gtx.Dp(6))
	case tipLeft:
		off = image.Pt(-dims.Size.X-gtx.Dp(6), 0)
	}
	if placed && u.winSize.X > 0 {
		origin := u.pointerAt.Sub(pos).Round()
		off = keepInWindow(off, origin, dims.Size, anchor, place, u.winSize, gtx.Dp(6))
	}
	op.Offset(off).Add(gtx.Ops)
	box.Add(gtx.Ops)
	op.Defer(gtx.Ops, at.Stop())
}

type tipProbe struct {
	tag   int
	id    string
	pos   f32.Point
	known bool
}

func (u *UI) tipProbeAt(gtx layout.Context, id string, anchor image.Point) (f32.Point, bool) {
	p := &u.tipProbe
	if p.id != id {
		p.id, p.known = id, false
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &p.tag, Kinds: pointer.Enter | pointer.Move})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			p.pos, p.known = e.Position, true
		}
	}
	pass := pointer.PassOp{}.Push(gtx.Ops)
	area := clip.Rect{Max: anchor}.Push(gtx.Ops)
	event.Op(gtx.Ops, &p.tag)
	area.Pop()
	pass.Pop()
	if !p.known {
		gtx.Execute(op.InvalidateCmd{})
	}
	return p.pos, p.known
}

func keepInWindow(off, origin, size, anchor image.Point, place tooltipPlace, win image.Point, gap int) image.Point {
	crosses := func(off image.Point) bool {
		x := origin.X + off.X
		return x < gap || x+size.X > win.X-gap
	}
	if (place == tipRight || place == tipLeft) && crosses(off) {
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

func (u *UI) stickyTooltipBox(gtx layout.Context, t *tooltip, id string, anchor image.Point, place tooltipPlace, width unit.Dp, content layout.Widget) {
	t.sticky = true
	u.stickyTip = t
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &t.box, Kinds: pointer.Enter | pointer.Leave | pointer.Move | pointer.Cancel})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			switch e.Kind {
			case pointer.Enter, pointer.Move:
				t.inBox = true
			default:
				t.inBox = false
				t.leftAt = gtx.Now
				gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(tooltipGrace)})
			}
		}
	}
	u.tooltipBox(gtx, id, anchor, place, width, func(gtx layout.Context) layout.Dimensions {
		m := op.Record(gtx.Ops)
		dims := content(gtx)
		call := m.Stop()
		pad := gtx.Dp(8)
		area := clip.Rect{Min: image.Pt(-pad, -pad), Max: dims.Size.Add(image.Pt(pad, pad))}.Push(gtx.Ops)
		event.Op(gtx.Ops, &t.box)
		call.Add(gtx.Ops)
		area.Pop()
		return dims
	})
}

func (u *UI) SetQuiet(on bool) { u.quiet = on }
