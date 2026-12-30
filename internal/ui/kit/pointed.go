package kit

import (
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
)

type Pointed struct {
	On    bool
	At    f32.Point
	Moved time.Time
	frame uint64
}

func (u *Kit) StartPointed(p *Pointed) {
	if p.frame+1 < u.Strokes.Frame {
		p.On = false
	}
	p.frame = u.Strokes.Frame
}

func (u *Kit) PointedBy(gtx layout.Context, tag event.Tag, p *Pointed, e pointer.Event) bool {
	switch e.Kind {
	case pointer.Leave, pointer.Cancel:
		p.On = false
	case pointer.Move:
		if u.movedOver(gtx, tag, e) {
			p.On, p.At, p.Moved = true, e.Position, gtx.Now
			return true
		}
	}
	return false
}

type pointerBox struct {
	name  string
	moved time.Time
	frame uint64
}

func (u *Kit) DrewBox(name string, moved time.Time) {
	u.box = pointerBox{name: name, moved: moved, frame: u.Strokes.Frame}
}

func (u *Kit) PointerBox() (name string, moved time.Time) {
	if u.box.frame != u.Strokes.Frame {
		return "", time.Time{}
	}
	return u.box.name, u.box.moved
}
