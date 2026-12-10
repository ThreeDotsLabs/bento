package kit

import (
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

func (u *Kit) FoldAllButtons(gtx layout.Context, ic IconSet, id string, expand, collapse *ActionClick, size unit.Dp) layout.Dimensions {
	button := func(b *ActionClick, act keymap.Action, name string, icon *widget.Icon) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.ButtonTip(gtx, id+name, "", b, act, TipBelow, func(gtx layout.Context) layout.Dimensions {
				return u.IconButton(gtx, &b.Clickable, id+name, icon, false, size)
			})
		})
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		button(expand, keymap.ExpandAll, ":expand-all", ic.ExpandAll),
		button(collapse, keymap.CollapseAll, ":collapse-all", ic.CollapseAll),
	)
}
