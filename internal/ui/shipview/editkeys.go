package shipview

import (
	"gioui.org/io/key"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

var (
	sendNowHint = keymap.Chord{Mods: key.ModShortcut | key.ModAlt, Name: key.NameReturn}.String()
)
