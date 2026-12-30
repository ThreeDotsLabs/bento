package kit

import (
	"image"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
)

type boxUp struct {
	t     *Tooltip
	came  time.Time
	frame uint64
}

func (b boxUp) liveFor(t *Tooltip, frame uint64) bool {
	return b.t != nil && b.t != t && b.frame+1 >= frame
}

func (t *Tooltip) came() time.Time {
	if t.Pinned {
		return t.pinAt
	}
	return t.Since.Add(TooltipDelay)
}

func (t *Tooltip) dismiss() {
	t.Hovering, t.InBox, t.LeftAt, t.Pinned = false, false, time.Time{}, false
}

func (u *Kit) pointerTakes(gtx layout.Context, t *Tooltip) bool {
	frame := u.Strokes.Frame
	came := t.came()
	if r := u.ringUp; r.liveFor(t, frame) {
		if came.Before(r.came) {
			u.unpin(t)
			t.dismiss()
			return false
		}
		r.t.ring.out = true
		u.ringUp = boxUp{}
		if r.frame == frame {
			gtx.Execute(op.InvalidateCmd{})
			return false
		}
	}
	u.ptrUp = boxUp{t: t, came: came, frame: frame}
	return true
}

func (u *Kit) PointerTip() *Tooltip {
	if t := u.ptrUp.t; t != nil && u.ptrUp.frame == u.Strokes.Frame && !t.Pinned {
		return t
	}
	return nil
}

func (u *Kit) ringTakes(gtx layout.Context, t *Tooltip) bool {
	frame := u.Strokes.Frame
	came := t.ring.since.Add(TooltipRingRest)
	if p := u.ptrUp; p.liveFor(t, frame) {
		if came.Before(p.came) {
			t.ring.out = true
			return false
		}
		u.unpin(p.t)
		p.t.dismiss()
		if u.StickyTip == p.t {
			u.StickyTip = nil
		}
		u.ptrUp = boxUp{}
		if p.frame == frame {
			t.ring.held = true
			u.WakeAt(gtx.Now)
			return false
		}
	}
	u.ringUp = boxUp{t: t, came: came, frame: frame}
	return true
}

func (u *Kit) PinTip(gtx layout.Context, t *Tooltip) {
	if t.Pinned {
		u.unpin(t)
		t.dismiss()
		gtx.Execute(op.InvalidateCmd{})
		return
	}
	if p := u.PinnedTip; p != nil && p != t {
		u.unpin(p)
		p.dismiss()
	}
	t.Pinned, t.pinAt = true, gtx.Now
	t.Since = gtx.Now.Add(-TooltipDelay)
	u.PinnedTip = t
	gtx.Execute(op.InvalidateCmd{})
}

func (u *Kit) UnpinTip() bool {
	t := u.PinnedTip
	if t == nil || !t.Pinned {
		u.PinnedTip = nil
		return false
	}
	u.unpin(t)
	t.dismiss()
	return true
}

func (u *Kit) unpin(t *Tooltip) {
	if t == nil {
		return
	}
	t.Pinned = false
	if u.PinnedTip == t {
		u.PinnedTip = nil
	}
}

func (u *Kit) pinPressed(gtx layout.Context, t *Tooltip) bool {
	pressed := false
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &t.pinTag, Kinds: pointer.Press})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Press {
			pressed = true
		}
	}
	return pressed && t.Pinned
}

func (u *Kit) pinListen(gtx layout.Context, t *Tooltip) {
	if !t.Pinned {
		return
	}
	far := 1 << 20
	m := op.Record(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	area := clip.Rect{Min: image.Pt(-far, -far), Max: image.Pt(far, far)}.Push(gtx.Ops)
	event.Op(gtx.Ops, &t.pinTag)
	area.Pop()
	pass.Pop()
	op.Defer(gtx.Ops, m.Stop())
}
