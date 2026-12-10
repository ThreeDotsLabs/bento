package ui

import (
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
)

type moveOutButton struct {
	click widget.Clickable
	menu  menus.Menu
}

func (u *UI) MoveOutItems(pane core.ID) []menus.MenuItem {
	if u.StartOutShown(pane) {
		return u.StartMoveItems(pane)
	}
	if u.state.MoveOutRefused(pane, u.now) != "" {
		return nil
	}
	sp, _, _, _ := u.state.Pane(pane)
	var items []menus.MenuItem
	for _, h := range u.state.MovePlacesAll(pane) {
		it := menus.MenuItem{Id: "start-move:" + string(h), Label: u.state.PlaceName(h) + "…", Action: func() { u.OpenMoveSheet(pane, h) }}
		if r, ok := u.state.RemEnv(h); ok {
			if why := u.state.RemEnvPlaceWhy(r, sp.ID, u.now); why != "" {
				it.Disabled, it.Line = true, why
			}
		}
		items = append(items, it)
	}
	return items
}

func (u *UI) MoveOutButton(gtx layout.Context, pane core.ID) layout.Dimensions {
	items := u.MoveOutItems(pane)
	if len(items) == 0 {
		return layout.Dimensions{}
	}
	if u.moveOut == nil {
		u.moveOut = map[core.ID]*moveOutButton{}
	}
	b := u.moveOut[pane]
	if b == nil {
		b = new(moveOutButton)
		b.menu.Area.Activation = pointer.ButtonPrimary
		b.menu.Area.AbsolutePosition = true
		u.moveOut[pane] = b
	}
	id := "btn:start-move:" + string(pane)
	if len(items) == 1 && !u.StartOutShown(pane) {
		it := items[0]
		label := "Move to " + it.Label
		if it.Disabled {
			return u.DisabledButton(gtx, id, label, it.Line)
		}
		if b.click.Clicked(gtx) {
			it.Action()
		}
		return u.Button(gtx, &b.click, id, label, false)
	}
	if !gtx.Enabled() {
		return u.Button(gtx, &b.click, id, "Move to…", false)
	}
	return b.menu.Layout(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
		return u.Button(gtx, &b.click, id, "Move to…", false)
	}, items)
}
