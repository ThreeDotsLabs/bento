package ui

import (
	"io"
	"strings"

	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

func (u *UI) Editor(ed *widget.Editor, hint string) material.EditorStyle {
	if u.editors == nil {
		u.editors = map[*widget.Editor]bool{}
	}
	u.editors[ed] = true
	return material.Editor(u.Th.Theme, ed, hint)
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
	filters := make([]event.Filter, 0, len(editingChords)+2)
	for _, n := range editingChords {
		filters = append(filters, key.Filter{Focus: ed, Name: n, Required: keymap.Shortcut(), Optional: key.ModShift})
	}
	if keymap.Current() == keymap.PC {
		filters = append(filters,
			key.Filter{Focus: ed, Name: keymap.NameInsert, Required: key.ModCtrl},
			key.Filter{Focus: ed, Name: keymap.NameInsert, Required: key.ModShift},
		)
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			return
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch keymap.InsertEdit(e) {
		case keymap.InsertCopy:
			insertCopy(gtx, ed)
		case keymap.InsertPaste:
			if !ed.ReadOnly {
				gtx.Execute(clipboard.ReadCmd{Tag: u.pasteTagOf(ed)})
			}
		default:
			if e.Name != keymap.NameInsert {
				editChord(ed, e.Name, e.Modifiers.Contain(key.ModShift))
			}
		}
	}
}

func insertCopy(gtx layout.Context, ed *widget.Editor) {
	if ed.Mask != 0 {
		return
	}
	if text := ed.SelectedText(); text != "" {
		gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(text))})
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
