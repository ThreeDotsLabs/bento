package ui

import (
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

func (u *UI) keyIsThePrograms(a keymap.Action) bool {
	if !u.terminalHasKeys() {
		return false
	}
	km := u.Km()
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
