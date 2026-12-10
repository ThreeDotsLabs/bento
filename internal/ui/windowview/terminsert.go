package windowview

import (
	"gioui.org/io/key"

	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

func insertAction(e key.Event) (keymap.Action, bool) {
	switch keymap.InsertEdit(e) {
	case keymap.InsertCopy:
		return keymap.TerminalCopy, true
	case keymap.InsertPaste:
		return keymap.TerminalPaste, true
	}
	return "", false
}
