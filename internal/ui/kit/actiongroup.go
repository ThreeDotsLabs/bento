package kit

import (
	"gioui.org/layout"
)

func (u *Kit) Tip(id string) *Tooltip {
	if u.Tips == nil {
		u.Tips = map[string]*Tooltip{}
	}
	t, ok := u.Tips[id]
	if !ok {
		t = &Tooltip{}
		u.Tips[id] = t
	}
	return t
}

func (u *Kit) TippedNow(gtx layout.Context, id, text string, w layout.Widget) layout.Dimensions {
	t := u.Tip(id)
	dims := u.HoverArea(gtx, t, w)
	if t.Hovering && !t.Showing(gtx.Now) {
		t.Since = gtx.Now.Add(-TooltipDelay)
	}
	if t.Showing(gtx.Now) {
		u.TooltipBox(gtx, id, dims.Size, TipOverPointer, 320, u.TipText(text))
	}
	return dims
}

func (u *Kit) Tipped(gtx layout.Context, id, text string, w layout.Widget) layout.Dimensions {
	t := u.Tip(id)
	dims := u.HoverArea(gtx, t, w)
	if t.Showing(gtx.Now) {
		u.TooltipBox(gtx, id, dims.Size, TipAbove, 320, u.TipText(text))
	}
	return dims
}
