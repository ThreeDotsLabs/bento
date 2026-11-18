package ui

import "github.com/ThreeDotsLabs/bento/internal/ui/uiview"

var Hidden = uiview.Presentation{TitleBar: true, StatusBar: true, Strips: true, Hints: true, Account: true, BentoNote: true}

func (u *UI) SetPresentation(p uiview.Presentation) { u.look = p }

func (u *UI) ReopenToolWindows() {
	for i := range u.docks.active {
		u.docks.active[i] = uiview.TwNone
	}
	u.restored = false
}
