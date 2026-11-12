package ui

import (
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

type prefixState struct {
	armed     bool
	tab       core.ID
	area      focusArea
	release   key.Name
	editEaten bool
	eatEdit   bool
}

func (u *UI) eatPrefixText() bool {
	u.shifts.other()
	p := &u.prefix
	switch {
	case p.armed:
		p.editEaten = true
		return true
	case p.eatEdit:
		p.eatEdit = false
		return true
	}
	return false
}

func (u *UI) armPrefix(gtx layout.Context, e key.Event) bool {
	if u.prefix.armed || e.State != key.Press || u.modal() != "" || !u.km().PrefixChord().Matches(e) {
		return false
	}
	u.prefix = prefixState{armed: true, tab: u.activeTabID(), area: u.focusArea, release: e.Name}
	gtx.Execute(op.InvalidateCmd{})
	return true
}

func (u *UI) prefixKey(gtx layout.Context, e key.Event, scopes []keymap.Scope, run func(keymap.Action)) bool {
	if !u.prefix.armed || e.State != key.Press {
		return false
	}
	if _, ok := keymap.FromEvent(e); !ok {
		return true
	}
	u.prefix.armed = false
	u.prefix.release = e.Name
	u.prefix.eatEdit = printableKey(e) && !u.prefix.editEaten
	u.prefix.editEaten = false
	gtx.Execute(op.InvalidateCmd{})
	if e.Name == key.NameEscape && e.Modifiers == 0 {
		return true
	}
	if a, ok := u.km().MatchPrefixed(e, scopes...); ok {
		run(a)
	}
	return true
}

func (u *UI) prefixRelease(e key.Event) bool {
	if e.State == key.Press && e.Name != key.NameShift {
		u.shifts.other()
	}
	if e.State != key.Release || u.prefix.release == "" || !strings.EqualFold(string(e.Name), string(u.prefix.release)) {
		return false
	}
	u.prefix.release = ""
	return true
}

func (u *UI) checkPrefix(inField bool) {
	p := &u.prefix
	if p.armed && (inField || u.modal() != "" || p.tab != u.activeTabID() || p.area != u.focusArea) {
		p.armed = false
	}
}

func (u *UI) shellHasKeys() bool {
	if u.focusArea != areaPane || !u.terminalFocused() {
		return false
	}
	tab, _ := u.state.ActiveTab()
	return u.shells(tab.Active().ID) != nil
}

func printableKey(e key.Event) bool {
	return e.Modifiers&^key.ModShift == 0 && (len(e.Name) == 1 || e.Name == key.NameSpace)
}

func (u *UI) lastPane() {
	active := "tab:" + string(u.activeTabID())
	for _, e := range u.recentEntries() {
		if e.current || e.dim || e.id == active {
			continue
		}
		u.openRecentEntry(e)
		return
	}
}

func (u *UI) sendPrefix() {
	tab, ok := u.state.ActiveTab()
	if !ok || len(tab.Panes) == 0 {
		return
	}
	if t := u.shells(tab.Active().ID); t != nil {
		sendPrefixTo(u.km(), t)
	}
}

func sendPrefixTo(km keymap.Keymap, t Terminal) {
	pc := km.PrefixChord()
	if pc.IsZero() {
		return
	}
	t.ClearSelection()
	_, _ = t.SendKey(key.Event{Name: pc.Name, Modifiers: pc.Mods, State: key.Press}, "")
}
