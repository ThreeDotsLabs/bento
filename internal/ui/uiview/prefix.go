package uiview

import (
	"gioui.org/io/key"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

func SendPrefixTo(km keymap.Keymap, t Terminal) {
	pc := km.PrefixChord()
	if pc.IsZero() {
		return
	}
	t.ClearSelection()
	_, _ = t.SendKey(key.Event{Name: pc.Name, Modifiers: pc.Mods, State: key.Press}, "")
}
