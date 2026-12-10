package kit

import (
	"image"
	"slices"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/widget"
)

func (u *Kit) GreyedStop(gtx layout.Context, id string, w layout.Widget) layout.Dimensions {
	tag := u.Tag("greyed:" + id)
	for {
		if _, ok := gtx.Event(key.FocusFilter{Target: tag}); !ok {
			break
		}
	}
	dims := w(gtx)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
	event.Op(gtx.Ops, tag)
	area.Pop()
	pass.Pop()
	u.noteRinged(tag)
	if gtx.Source.Focused(tag) {
		u.Ring(gtx, tag, image.Rectangle{Max: dims.Size}, ButtonRadius(gtx))
	}
	return dims
}

func (u *Kit) GreyedTag(id string) event.Tag { return u.Tag("greyed:" + id) }

func (u *Kit) GreyedMember(gtx layout.Context, c *widget.Clickable, w layout.Widget) layout.Dimensions {
	for {
		if _, ok := gtx.Event(key.FocusFilter{Target: c}); !ok {
			break
		}
	}
	u.greyedMembers = append(u.greyedMembers, c)
	dims := w(gtx)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
	event.Op(gtx.Ops, c)
	area.Pop()
	pass.Pop()
	return dims
}

func (u *Kit) isGreyedMember(tag event.Tag) bool {
	return slices.Contains(u.drawnGreyedMembers, tag)
}
