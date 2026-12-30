package uiview

import (
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

func SubmitHint() string { return keymap.Chord{Mods: keymap.Shortcut(), Name: key.NameReturn}.String() }

func SuggestionWords(body, newWorktree string) string {
	if newWorktree == "" {
		body = strings.ReplaceAll(body, core.NewWorktreeKey+", or ", "")
	}
	return strings.NewReplacer(core.StartAndOpenKey, keymap.Spell("⌘Return"), core.NewWorktreeKey, newWorktree).Replace(body)
}

func SubmitChord(gtx layout.Context, ed *widget.Editor) (pressed, alt bool) {
	for {
		ev, ok := gtx.Event(key.Filter{Focus: ed, Name: key.NameReturn, Required: keymap.Shortcut(), Optional: key.ModAlt})
		if !ok {
			return pressed, alt
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			pressed = true
			alt = alt || e.Modifiers.Contain(key.ModAlt)
		}
	}
}
