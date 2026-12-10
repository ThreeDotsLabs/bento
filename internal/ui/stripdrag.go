package ui

import (
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const dragSlop unit.Dp = 4

const dropReach unit.Dp = 48

const (
	stripSlot      unit.Dp = 32
	stripLineWidth unit.Dp = 20
)

const (
	previewAlpha       = 0x24
	previewClosedAlpha = 0x0f
)

type stripDrag struct {
	tag       struct{}
	id        uiview.ToolWindowID
	from, pos f32.Point
	active    bool
	grab      f32.Point
}

type stripIcon struct {
	id uiview.ToolWindowID
	r  image.Rectangle
}

type dropTarget struct {
	s      *side
	k      dock
	before uiview.ToolWindowID
	lineY  int
}

func (d *stripDrag) arm(id uiview.ToolWindowID, grab f32.Point) { d.id, d.grab = id, grab }

func (d *stripDrag) dragging(id uiview.ToolWindowID) bool { return d.active && d.id == id }

func (d *stripDrag) reset() { d.id, d.active = uiview.TwNone, false }

func (d *stripDrag) cancel(u *UI) bool {
	if !d.active {
		return false
	}
	d.end(u)
	return true
}

func (d *stripDrag) end(u *UI) {
	if d.active {
		switch u.focusArea {
		case uiview.AreaPane:
			u.askRefocus()
		case uiview.AreaConcierge:
			u.Term.Refocus = core.CallerConcierge
		case uiview.AreaTerminal:
			u.askRefocus()
		}
	}
	d.reset()
}

func (d *stripDrag) update(u *UI, gtx layout.Context) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &d.tag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Press:
			d.reset()
			d.from, d.pos = e.Position, e.Position
		case pointer.Drag:
			if d.id == uiview.TwNone {
				continue
			}
			d.pos = e.Position
			if dv := e.Position.Sub(d.from); !d.active && math.Hypot(float64(dv.X), float64(dv.Y)) >= float64(gtx.Dp(dragSlop)) {
				d.active = true
				gtx.Execute(pointer.GrabCmd{Tag: &d.tag, ID: e.PointerID})
				gtx.Execute(key.FocusCmd{Tag: &u.rootTag})
			}
		case pointer.Release:
			if d.active {
				if t, ok := d.target(u, gtx); ok {
					u.moveToolWindow(d.id, t.k, t.before)
				}
			}
			d.end(u)
		case pointer.Cancel:
			d.end(u)
		}
	}
}

func (d *stripDrag) target(u *UI, gtx layout.Context) (dropTarget, bool) {
	reach := float32(gtx.Dp(dropReach))
	for i := range u.sides {
		s := &u.sides[i]
		r := s.stripAt
		if r.Empty() || d.pos.Y < float32(r.Min.Y) || d.pos.Y >= float32(r.Max.Y) ||
			d.pos.X < float32(r.Min.X)-reach || d.pos.X >= float32(r.Max.X)+reach {
			continue
		}
		y := int(d.pos.Y) - r.Min.Y
		g := 0
		switch {
		case y >= r.Dy()/2:
			g = 2
		case s.lineY >= 0 && y >= s.lineY:
			g = 1
		}
		t := dropTarget{s: s, k: [3]dock{s.top, s.bottom, s.foot}[g], before: uiview.TwNone}
		pad := gtx.Dp(theme.PadSmall)
		var last *stripIcon
		for j := range s.icons[g] {
			ic := &s.icons[g][j]
			if ic.id == d.id {
				continue
			}
			if y < (ic.r.Min.Y+ic.r.Max.Y)/2 {
				t.before, t.lineY = ic.id, ic.r.Min.Y-pad/2
				return t, true
			}
			last = ic
		}
		switch {
		case last != nil:
			t.lineY = last.r.Max.Y + pad/2
		case !s.slots[g].Empty():
			t.lineY = (s.slots[g].Min.Y + s.slots[g].Max.Y) / 2
		case g == 0:
			t.lineY = pad / 2
		case g == 1:
			t.lineY = s.lineY + pad
		default:
			t.lineY = r.Dy() - pad/2
		}
		return t, true
	}
	return dropTarget{}, false
}

func (d *stripDrag) layout(u *UI, gtx layout.Context) {
	if !d.active {
		return
	}
	area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
	pointer.CursorGrabbing.Add(gtx.Ops)
	area.Pop()
	if t, ok := d.target(u, gtx); ok {
		u.layoutDropPreview(gtx, d.id, t)
		r := t.s.stripAt
		inset, h := gtx.Dp(2), gtx.Dp(2)
		y := r.Min.Y + t.lineY - h/2
		kit.FillRectAt(gtx, image.Rect(r.Min.X+inset, y, r.Max.X-inset, y+h), theme.Accent)
	}
	size := gtx.Dp(32)
	at := image.Pt(int(d.pos.X-d.grab.X), int(d.pos.Y-d.grab.Y))
	defer op.Offset(at).Push(gtx.Ops).Pop()
	func() {
		defer clip.Rect{Max: image.Pt(size, size)}.Push(gtx.Ops).Pop()
		kit.SemanticArea(gtx, "strip:in-hand")
	}()
	defer paint.PushOpacity(gtx.Ops, 0.6).Pop()
	kit.FillRoundRect(gtx, image.Pt(size, size), theme.Selected, gtx.Dp(theme.Radius))
	gtx.Constraints = layout.Exact(image.Pt(size, size))
	layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		s := gtx.Dp(theme.IconStrip)
		gtx.Constraints = layout.Exact(image.Pt(s, s))
		return toolWindows[d.id].icon(&u.icons, gtx, theme.Text)
	})
}

func (u *UI) pressArea(gtx layout.Context, tag *bool, id uiview.ToolWindowID, w layout.Widget) layout.Dimensions {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: tag, Kinds: pointer.Press})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Buttons == pointer.ButtonPrimary {
			u.drag.arm(id, e.Position)
		}
	}
	m := op.Record(gtx.Ops)
	dims := w(gtx)
	call := m.Stop()
	defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, tag)
	call.Add(gtx.Ops)
	return dims
}

func (u *UI) dropPlace(gtx layout.Context, id uiview.ToolWindowID, t dropTarget) (r image.Rectangle, closed, ok bool) {
	after := u.docks.clone()
	closed = !after.shown(id)
	after.move(id, t.k, t.before)
	after.show(id)
	bgtx := gtx
	bgtx.Constraints = layout.Exact(u.plan.size)
	p := u.planBody(bgtx, &after, false)
	r = p.dock[t.k]
	return r.Add(image.Pt(0, u.bodyTop)), closed, !r.Empty()
}

func (u *UI) layoutDropPreview(gtx layout.Context, id uiview.ToolWindowID, t dropTarget) {
	r, closed, ok := u.dropPlace(gtx, id, t)
	if !ok {
		return
	}
	fill, alpha := theme.Accent, uint8(previewAlpha)
	if closed {
		alpha = previewClosedAlpha
	}
	fill.A = alpha
	kit.FillRectAt(gtx, r, fill)
	labelRect(gtx, r, "drop-preview:"+dockKeys[t.k])
	edge := gtx.Dp(2)
	if closed {
		dashedRect(gtx, r, theme.Accent, edge)
		return
	}
	in := r.Inset(edge)
	kit.FillRectAt(gtx, image.Rect(r.Min.X, r.Min.Y, r.Max.X, in.Min.Y), theme.Accent)
	kit.FillRectAt(gtx, image.Rect(r.Min.X, in.Max.Y, r.Max.X, r.Max.Y), theme.Accent)
	kit.FillRectAt(gtx, image.Rect(r.Min.X, in.Min.Y, in.Min.X, in.Max.Y), theme.Accent)
	kit.FillRectAt(gtx, image.Rect(in.Max.X, in.Min.Y, r.Max.X, in.Max.Y), theme.Accent)
}

func dashedRect(gtx layout.Context, r image.Rectangle, c color.NRGBA, w int) {
	if w <= 0 || r.Dx() < 2*w || r.Dy() < 2*w {
		return
	}
	dash, gap := 3*w, 2*w
	for x := r.Min.X; x < r.Max.X; x += dash + gap {
		e := min(x+dash, r.Max.X)
		kit.FillRectAt(gtx, image.Rect(x, r.Min.Y, e, r.Min.Y+w), c)
		kit.FillRectAt(gtx, image.Rect(x, r.Max.Y-w, e, r.Max.Y), c)
	}
	for y := r.Min.Y + w; y < r.Max.Y-w; y += dash + gap {
		e := min(y+dash, r.Max.Y-w)
		kit.FillRectAt(gtx, image.Rect(r.Min.X, y, r.Min.X+w, e), c)
		kit.FillRectAt(gtx, image.Rect(r.Max.X-w, y, r.Max.X, e), c)
	}
}

func labelRect(gtx layout.Context, r image.Rectangle, name string) {
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	kit.SemanticArea(gtx, name)
}
