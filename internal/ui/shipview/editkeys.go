package shipview

import (
	"gioui.org/io/key"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

func sendNowHint() string {
	return keymap.Chord{Mods: keymap.Shortcut() | key.ModAlt, Name: key.NameReturn}.String()
}
