package kit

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

const TooltipDelay = 500 * time.Millisecond

const TooltipGrace = 400 * time.Millisecond

const TooltipWarm = 600 * time.Millisecond

type Tooltip struct {
	Tag      int
	Hovering bool
	Since    time.Time
	Pos      f32.Point
	Sticky   bool
	Box      int
	InBox    bool
	LeftAt   time.Time
	Aiming   bool
	AimRow   int
	AimAt    time.Time
}

func (t *Tooltip) Follow(gtx layout.Context, shown, under int, same bool) int {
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
	grace := t.Sticky && !t.LeftAt.IsZero() && now.Sub(t.LeftAt) < TooltipGrace
	return (t.Hovering || t.InBox || grace) && !now.Before(t.Since.Add(TooltipDelay))
}

func (u *Kit) HoverArea(gtx layout.Context, t *Tooltip, w layout.Widget) layout.Dimensions {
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
		case pointer.Enter, pointer.Move:
			if !t.Hovering && !t.Showing(gtx.Now) {
				t.Since = gtx.Now
				switch {
				case u.AimedAt(t, gtx.Now):
					t.Since = gtx.Now.Add(SubmenuAim - TooltipDelay)
				case gtx.Now.Before(u.TipWarmUntil):
					t.Since = gtx.Now.Add(-TooltipDelay)
				}
			}
			t.Hovering, t.LeftAt = true, time.Time{}
			t.Pos = e.Position
		case pointer.Leave:
			up := t.Showing(gtx.Now)
			t.Hovering = false
			if t.Sticky && up {
				t.LeftAt = gtx.Now
				gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(TooltipGrace)})
			}
		default:
			t.Hovering, t.LeftAt = false, time.Time{}
		}
	}
	macro := op.Record(gtx.Ops)
	dims := w(gtx)
	call := macro.Stop()
	defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &t.Tag)
	call.Add(gtx.Ops)
	if t.Hovering && !t.Showing(gtx.Now) {
		gtx.Execute(op.InvalidateCmd{At: t.Since.Add(TooltipDelay)})
	}
	if t.Hovering && t.Showing(gtx.Now) && u.StickyTip != nil && u.StickyTip != t {
		u.StickyTip.LeftAt, u.StickyTip.InBox = time.Time{}, false
		u.StickyTip = nil
	}
	return dims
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
)

func (u *Kit) TooltipBox(gtx layout.Context, id string, anchor image.Point, place TooltipPlace, width unit.Dp, content layout.Widget) {
	if u.Quiet {
		return
	}
	u.TipWarmUntil = gtx.Now.Add(TooltipWarm)
	measure := op.Record(gtx.Ops)
	mgtx := gtx
	mgtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(width), gtx.Dp(600))}
	dims := u.Surface(mgtx, 4, u.Area(id, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(8).Layout(gtx, content)
	}))
	box := measure.Stop()

	pos, placed := u.TipProbeAt(gtx, id, anchor)
	at := op.Record(gtx.Ops)
	off := image.Pt(anchor.X-dims.Size.X, -dims.Size.Y-gtx.Dp(6))
	switch place {
	case TipRight:
		off = image.Pt(anchor.X+gtx.Dp(6), 0)
	case TipBelow:
		off = image.Pt(0, anchor.Y+gtx.Dp(6))
	case TipBelowEnd:
		off = image.Pt(anchor.X-dims.Size.X, anchor.Y+gtx.Dp(6))
	case TipLeft:
		off = image.Pt(-dims.Size.X-gtx.Dp(6), 0)
	}
	if placed && u.WinSize.X > 0 {
		origin := u.PointerAt.Sub(pos).Round()
		off = KeepInWindow(off, origin, dims.Size, anchor, place, u.WinSize, gtx.Dp(6))
	}
	op.Offset(off).Add(gtx.Ops)
	box.Add(gtx.Ops)
	op.Defer(gtx.Ops, at.Stop())
}

type TipProbe struct {
	Tag   int
	Id    string
	Pos   f32.Point
	Known bool
}

func (u *Kit) TipProbeAt(gtx layout.Context, id string, anchor image.Point) (f32.Point, bool) {
	p := &u.TipProbe
	if p.Id != id {
		p.Id, p.Known = id, false
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &p.Tag, Kinds: pointer.Enter | pointer.Move})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			p.Pos, p.Known = e.Position, true
		}
	}
	pass := pointer.PassOp{}.Push(gtx.Ops)
	area := clip.Rect{Max: anchor}.Push(gtx.Ops)
	event.Op(gtx.Ops, &p.Tag)
	area.Pop()
	pass.Pop()
	if !p.Known {
		gtx.Execute(op.InvalidateCmd{})
	}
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
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &t.Box, Kinds: pointer.Enter | pointer.Leave | pointer.Move | pointer.Cancel})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			switch e.Kind {
			case pointer.Enter, pointer.Move:
				t.InBox = true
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
}
