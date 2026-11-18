package shipview

import (
	"fmt"
	"image"
	"image/color"
	"slices"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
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
	label, tip := fmt.Sprintf("Hidden %d", n), fmt.Sprintf("%s hidden. Click to choose what the tree hides.", kit.Plural(n, "file is", "files are"))
	if n == 0 {
		label, tip = "Hide", "Nothing is hidden. Click to choose what the tree hides."
	}
	gtx.Constraints.Min.X = 0
	return c.menu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		return u.TextTip(gtx, id+":hidden", tip, func(gtx layout.Context) layout.Dimensions {
			return u.ChipBox(gtx, &c.click, id+":hidden", c.menu.Area.Active(), func(gtx layout.Context, colour color.NRGBA) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(kit.LabelledBox(fmt.Sprintf("%s:hidden:%d", id, n), u.Label(theme.FontUI, theme.TextSizeSmall, colour, label).Layout)),
					kit.Hspace(2),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, u.Icons().Expanded, theme.IconChevron, colour)
					}),
				)
			})
		})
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

type hideChips struct {
	clicks [uiview.HideKinds]widget.Clickable
}

type ChipDetail int

const (
	ChipNames ChipDetail = iota
	chipCounts
	ChipIcons
)

var (
	chipsAll   = []uiview.HideKind{uiview.HideReviewed, uiview.HideGenerated, uiview.HideIdentical}
	chipsMain  = []uiview.HideKind{uiview.HideReviewed, uiview.HideGenerated}
	chipsExtra = []uiview.HideKind{uiview.HideIdentical}
)

func (c *hideChips) layout(u *ShipView, gtx layout.Context, id string, h core.TreeHide, of uiview.HiddenFiles, set func(uiview.HideKind, bool), kinds []uiview.HideKind) layout.Dimensions {
	c.update(gtx, h, set)
	room := gtx.Constraints.Max.X
	gtx.Constraints.Min.X = 0
	detail := ChipIcons
	for _, d := range []ChipDetail{ChipNames, chipCounts} {
		if c.measure(u, gtx, id, h, of, d, kinds) <= room {
			detail = d
			break
		}
	}
	return c.row(u, gtx, id, h, of, detail, kinds)
}

func (c *hideChips) spill(u *ShipView, gtx layout.Context, id string, h core.TreeHide, of uiview.HiddenFiles, room, above int) bool {
	if of[uiview.HideIdentical] == 0 || c.measure(u, gtx, id, h, of, ChipNames, chipsAll) <= room {
		return false
	}
	return c.measure(u, gtx, id, h, of, ChipNames, chipsExtra) <= above
}

func (c *hideChips) update(gtx layout.Context, h core.TreeHide, set func(uiview.HideKind, bool)) {
	for _, k := range uiview.HideChipKinds {
		if c.clicks[k.Kind].Clicked(gtx) {
			set(k.Kind, !uiview.Hides(h, k.Kind))
		}
	}
}

func (c *hideChips) width(u *ShipView, gtx layout.Context, id string, h core.TreeHide, of uiview.HiddenFiles, kinds []uiview.HideKind) int {
	return c.measure(u, gtx, id, h, of, ChipNames, kinds)
}

func (c *hideChips) measure(u *ShipView, gtx layout.Context, id string, h core.TreeHide, of uiview.HiddenFiles, detail ChipDetail, kinds []uiview.HideKind) int {
	gtx.Constraints = layout.Constraints{Max: image.Pt(1<<20, gtx.Constraints.Max.Y)}
	rec := op.Record(gtx.Ops)
	dims := c.row(u, gtx, id, h, of, detail, kinds)
	rec.Stop()
	return dims.Size.X
}

func (c *hideChips) row(u *ShipView, gtx layout.Context, id string, h core.TreeHide, of uiview.HiddenFiles, detail ChipDetail, kinds []uiview.HideKind) layout.Dimensions {
	var children []layout.FlexChild
	for _, k := range uiview.HideChipKinds {
		if !slices.Contains(kinds, k.Kind) || (k.Kind == uiview.HideIdentical && of[k.Kind] == 0) {
			continue
		}
		if len(children) > 0 {
			children = append(children, kit.Hspace(theme.PadSmall))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.HideChip(gtx, &c.clicks[k.Kind], id+":hide-"+k.ID, k.Name, u.HideIcon(k.Kind), of[k.Kind], uiview.Hides(h, k.Kind), detail)
		}))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}
