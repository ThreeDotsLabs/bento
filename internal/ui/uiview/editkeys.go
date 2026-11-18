package uiview

import (
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

var SubmitHint = keymap.Chord{Mods: key.ModShortcut, Name: key.NameReturn}.String()

func SubmitChord(gtx layout.Context, ed *widget.Editor) (pressed, alt bool) {
	for {
		ev, ok := gtx.Event(key.Filter{Focus: ed, Name: key.NameReturn, Required: key.ModShortcut, Optional: key.ModAlt})
		if !ok {
			return pressed, alt
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			pressed = true
			alt = alt || e.Modifiers.Contain(key.ModAlt)
		}
	}
}
