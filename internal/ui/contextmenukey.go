package ui

import (
	"slices"

	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

var contextMenuKeys = []keymap.Action{keymap.ContextMenu, keymap.ContextMenuKey}

func (u *UI) menuOfKeyboard() (*menus.Menu, key.FocusCmd, bool) {
	var row *menus.Menu
	for _, m := range u.openMenus {
		has, tag := m.OfKeyboard()
		switch {
		case !has || m.Area.Active():
		case tag != nil:
			return m, key.FocusCmd{Tag: tag}, true
		case row == nil:
			row = m
		}
	}
	return row, key.FocusCmd{}, row != nil
}

func (u *UI) showContextMenu(gtx layout.Context) bool {
	if u.Modal() != "" || u.AnyMenuOpen() {
		return false
	}
	m, back, ok := u.menuOfKeyboard()
	if !ok {
		if m, ok = u.frontTabMenu(); !ok {
			return false
		}
	}
	m.OpenByKey(gtx, &u.Menus, back.Tag)
	u.WakeAt(gtx.Now)
	return true
}

func (u *UI) menuKeyOpens() bool { return u.menuHere }

func (u *UI) noteMenuHere(gtx layout.Context) {
	if open := u.AnyMenuOpen(); open != u.menuOver {
		u.menuOver = open
		u.WakeAt(gtx.Now)
	}
	if u.Modal() != "" || u.menuOver {
		return
	}
	_, _, has := u.menuOfKeyboard()
	if !has {
		_, has = u.frontTabMenu()
	}
	if has != u.menuHere {
		u.menuHere = has
		u.WakeAt(gtx.Now)
	}
}

func (u *UI) askContextMenu(gtx layout.Context) {
	u.menuAsked = true
	u.WakeAt(gtx.Now)
}

func (u *UI) openAskedMenu(gtx layout.Context) {
	if u.menuAsked {
		u.menuAsked = false
		u.showContextMenu(gtx)
	}
}

func (u *UI) frontTabMenu() (*menus.Menu, bool) {
	if u.focusArea != uiview.AreaPane {
		return nil, false
	}
	tab, ok := u.state.ActiveTab()
	if !ok {
		return nil, false
	}
	m := &u.Row(tab.ID).Menu
	return m, slices.Contains(u.openMenus, m) && !m.IsButtonMenu()
}

func menuKeyFilter(km keymap.Keymap, f key.Filter) bool {
	c := km.Chord(keymap.ContextMenuKey)
	return !c.IsZero() && !c.Prefix && c.Mods == 0 && c.Name == key.NameMenu && f.Name == c.Name && f.Required == 0
}
