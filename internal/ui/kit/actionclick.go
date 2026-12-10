package kit

import (
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

type ActionClick struct {
	widget.Clickable
	act   keymap.Action
	count func(keymap.Action)
}

func (b *ActionClick) Clicked(gtx layout.Context) bool {
	if !b.Clickable.Clicked(gtx) {
		return false
	}
	if b.act != "" && b.count != nil {
		b.count(b.act)
	}
	return true
}

func (u *Kit) For(b *ActionClick, act keymap.Action) *widget.Clickable {
	b.act, b.count = act, u.CountClickOf
	return &b.Clickable
}

func (u *Kit) ButtonTip(gtx layout.Context, id, title string, b *ActionClick, act keymap.Action, place TooltipPlace, w layout.Widget) layout.Dimensions {
	u.For(b, act)
	return u.ActionTip(gtx, id, title, act, place, w)
}
