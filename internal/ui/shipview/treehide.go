package shipview

import (
	"fmt"
	"image/color"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type hiddenChip struct {
	click widget.Clickable
	menu  menus.Menu
}

func (c *hiddenChip) layout(u *ShipView, gtx layout.Context, id string, h core.TreeHide, of, hidden uiview.HiddenFiles, set func(uiview.HideKind, bool)) layout.Dimensions {
	if of.Total() == 0 {
		return layout.Dimensions{}
	}
	c.menu.Area.Activation = pointer.ButtonPrimary
	c.menu.Area.AbsolutePosition = true
	c.click.Clicked(gtx)
	n := hidden.Total()
	label := fmt.Sprintf("Hidden %d", n)
	if n == 0 {
		label = "Hide"
	}
	gtx.Constraints.Min.X = 0
	return c.menu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		chip := func(gtx layout.Context) layout.Dimensions {
			return u.ChipBox(gtx, &c.click, id+":hidden", c.menu.Area.Active(), func(gtx layout.Context, colour color.NRGBA) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(kit.LabelledBox(fmt.Sprintf("%s:hidden:%d", id, n), u.Label(theme.FontUI, theme.TextSizeSmall, colour, label).Layout)),
					kit.Hspace(2),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, u.Icons().Expanded, theme.IconChevron, colour)
					}),
				)
			})
		}
		if n == 0 {
			return chip(gtx)
		}
		return u.TextTip(gtx, id+":hidden", kit.Plural(n, "hidden file", "hidden files"), chip)
	}, func() []menus.MenuItem {
		var items []menus.MenuItem
		for _, k := range uiview.HideChipKinds {
			if k.Kind == uiview.HideIdentical && of[k.Kind] == 0 {
				continue
			}
			on := uiview.Hides(h, k.Kind)
			items = append(items, menus.MenuItem{Id: "hide-" + k.ID, Label: k.Name, Hint: kit.Plural(of[k.Kind], "file", "files"), Ticked: on, Action: func() { set(k.Kind, !on) }})
		}
		return items
	})
}
