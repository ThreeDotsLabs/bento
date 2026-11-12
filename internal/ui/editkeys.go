package ui

import (
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

func (u *UI) editor(ed *widget.Editor, hint string) material.EditorStyle {
	if u.editors == nil {
		u.editors = map[*widget.Editor]bool{}
	}
	u.editors[ed] = true
	return material.Editor(u.th.Theme, ed, hint)
}

var editingChords = []key.Name{
	key.NameLeftArrow, key.NameRightArrow, key.NameUpArrow, key.NameDownArrow,
	key.NameDeleteBackward, key.NameDeleteForward,
}

func (u *UI) editingKeys(gtx layout.Context) {
	u.editorsPrev, u.editors = u.editors, u.editorsPrev
	clear(u.editors)
	var ed *widget.Editor
	for e := range u.editorsPrev {
		if gtx.Source.Focused(e) {
			ed = e
			break
		}
	}
	if ed == nil {
		return
	}
	filters := make([]event.Filter, 0, len(editingChords))
	for _, n := range editingChords {
		filters = append(filters, key.Filter{Focus: ed, Name: n, Required: key.ModCommand, Optional: key.ModShift})
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			return
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			editChord(ed, e.Name, e.Modifiers.Contain(key.ModShift))
		}
	}
}

func editChord(ed *widget.Editor, name key.Name, shift bool) {
	caret, anchor := ed.Selection()
	text := []rune(ed.Text())
	move := func(to int) {
		if shift {
			ed.SetCaret(to, anchor)
		} else {
			ed.SetCaret(to, to)
		}
	}
	switch name {
	case key.NameLeftArrow:
		move(lineStart(text, caret))
	case key.NameRightArrow:
		move(lineEnd(text, caret))
	case key.NameUpArrow:
		move(0)
	case key.NameDownArrow:
		move(len(text))
	case key.NameDeleteBackward:
		if caret != anchor {
			ed.Delete(-1)
			return
		}
		if start := lineStart(text, caret); start < caret {
			ed.SetCaret(start, caret)
		}
		ed.Delete(-1)
	case key.NameDeleteForward:
		if caret != anchor {
			ed.Delete(1)
			return
		}
		if end := lineEnd(text, caret); end > caret {
			ed.SetCaret(end, caret)
		}
		ed.Delete(1)
	}
}

func lineStart(text []rune, pos int) int {
	for pos > 0 && text[pos-1] != '\n' {
		pos--
	}
	return pos
}

func lineEnd(text []rune, pos int) int {
	for pos < len(text) && text[pos] != '\n' {
		pos++
	}
	return pos
}

var (
	submitHint  = keymap.Chord{Mods: key.ModShortcut, Name: key.NameReturn}.String()
	sendNowHint = keymap.Chord{Mods: key.ModShortcut | key.ModAlt, Name: key.NameReturn}.String()
)

func submitChord(gtx layout.Context, ed *widget.Editor) (pressed, alt bool) {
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
