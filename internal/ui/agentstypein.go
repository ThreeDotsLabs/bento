package ui

import (
	"time"

	"gioui.org/io/key"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) listIntoPane() {
	if u.focusArea == uiview.AreaAgents {
		u.Agents.EndArrowRun()
	}
	u.spacesRun = spacesArrowRun{}
	u.focusArea = uiview.AreaPane
	u.main.focusedTab = ""
}

func (u *UI) typesIntoAgent() bool {
	if u.focusArea != uiview.AreaAgents || u.Modal() != "" || u.VimOn() {
		return false
	}
	_, ok := u.Agents.TypingGoesIn(&u.WindowView)
	return ok
}

func (u *UI) typeIntoAgent(text string) {
	tab, ok := u.state.ActiveTab()
	if !ok || len(tab.Panes) == 0 || text == "" {
		return
	}
	u.listIntoPane()
	u.TypeIntoPane(tab.Active().ID, text)
}

func (u *UI) typeEditIntoAgent(e key.EditEvent, now time.Time) bool {
	if !u.typesIntoAgent() {
		return false
	}
	u.typeIntoAgent(e.Text)
	u.typedInAt = now
	return true
}

func (u *UI) keyAfterTypedIn(e key.Event, now time.Time) bool {
	if u.typedInAt.IsZero() || isModifierName(e.Name) {
		return false
	}
	after := now.Sub(u.typedInAt) <= kit.HeldWait
	u.typedInAt = time.Time{}
	return after
}

func agentText(e key.Event) string {
	if e.Modifiers&^key.ModShift != 0 || len(e.Name) != 1 {
		return ""
	}
	c := e.Name[0]
	switch {
	case c >= 'A' && c <= 'Z':
		if !e.Modifiers.Contain(key.ModShift) {
			c += 'a' - 'A'
		}
	case e.Modifiers != 0:
		return ""
	case c >= '0' && c <= '9', c == '/', c == '.', c == '-':
	default:
		return ""
	}
	return string(c)
}

func isModifierName(n key.Name) bool {
	switch n {
	case key.NameShift, key.NameCtrl, key.NameAlt, key.NameCommand, key.NameSuper:
		return true
	}
	return false
}
