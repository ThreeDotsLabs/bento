package ui

import (
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type prefixState struct {
	armed     bool
	tab       core.ID
	area      uiview.FocusArea
	release   key.Name
	editEaten bool
	eatEdit   bool
	scopes    []keymap.Scope
	miss      string
	missUntil time.Time
}

func (u *UI) EatPrefixText() bool {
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

func (u *UI) ArmPrefix(gtx layout.Context, e key.Event, scopes []keymap.Scope) bool {
	if u.prefix.armed || e.State != key.Press || u.Modal() != "" || !u.Km().PrefixChord().Matches(e) {
		return false
	}
	u.prefix = prefixState{armed: true, tab: u.keyTabID(), area: u.focusArea, release: e.Name, scopes: scopes}
	gtx.Execute(op.InvalidateCmd{})
	return true
}

func (u *UI) PrefixKey(gtx layout.Context, e key.Event, scopes []keymap.Scope, run func(keymap.Action)) bool {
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
	if a, ok := u.Km().MatchPrefixed(e, scopes...); ok {
		run(a)
		return true
	}
	if c, ok := keymap.FromEvent(e); ok {
		c.Prefix = true
		u.prefix.miss, u.prefix.missUntil = u.Km().Format(c), gtx.Now.Add(prefixMissFor)
	}
	return true
}

const prefixMissFor = 2 * time.Second

func (u *UI) PrefixRelease(e key.Event) bool {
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
	if p.armed && (inField || u.Modal() != "" || p.tab != u.keyTabID() || p.area != u.focusArea) {
		p.armed = false
	}
}

func (u *UI) shellHasKeys() bool {
	if u.focusArea == uiview.AreaTerminal {
		tab, ok := u.state.TerminalTabActive()
		return ok && len(tab.Panes) > 0 && u.shells(tab.Active().ID) != nil
	}
	if u.focusArea != uiview.AreaPane || !u.terminalFocused() {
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
		if e.Current || e.Dim || e.Id == active {
			continue
		}
		u.openRecentEntry(e)
		return
	}
}

func (u *UI) prefixTerminal() uiview.Terminal {
	tab, ok := u.state.ActiveTab()
	if u.focusArea == uiview.AreaTerminal {
		tab, ok = u.state.TerminalTabActive()
	}
	if !ok || len(tab.Panes) == 0 || u.shells == nil {
		return nil
	}
	if p := tab.Active(); core.Splittable(p.Kind) {
		return u.shells(p.ID)
	}
	return nil
}

func (u *UI) sendPrefix() {
	if t := u.prefixTerminal(); t != nil {
		uiview.SendPrefixTo(u.Km(), t)
	}
}
