package ui

import (
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

func (u *UI) keyIsThePrograms(a keymap.Action) bool {
	if !u.terminalHasKeys() {
		return false
	}
	return u.leftToProgram(u.Km(), a)
}

func (u *UI) leftToProgram(km keymap.Keymap, a keymap.Action) bool {
	return km.LeftToTerminal(a) || u.fullScreenKeys && km.LeftToFullScreen(a)
}

func (u *UI) noteFullScreen(gtx layout.Context) {
	u.fullScreenKeys = u.Term.FullScreenHasKeys(&u.WindowView, gtx)
}

func (u *UI) KeyHere(a keymap.Action) string {
	if u.keyIsThePrograms(a) {
		return ""
	}
	return u.Hint(a)
}
