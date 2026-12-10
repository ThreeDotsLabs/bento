package keymap

import (
	"strings"
	"sync/atomic"

	"gioui.org/io/key"
)

var macKeyWords atomic.Bool

func UseKeyWords(on bool) {
	if macKeyWords.Swap(on) != on {
		nameAfterKeys()
	}
}

func KeyWords() bool { return Current() == PC || macKeyWords.Load() }

var macWords = keyWords{
	mods:  map[rune]string{'⌃': "Ctrl", '⌥': "Opt", '⇧': "Shift", '⌘': "Cmd"},
	order: []string{"Ctrl", "Opt", "Shift", "Cmd"},
	keys:  map[rune]string{'↩': "Return", '⌫': "Delete"},
	enter: "Return",
}

func (c Chord) macWordsString() string {
	return strings.Join(append(macModWords(c.Mods), macKeyName(c.Name)), "+")
}

func macModWords(m key.Modifiers) []string {
	var parts []string
	if m.Contain(key.ModCtrl) {
		parts = append(parts, "Ctrl")
	}
	if m.Contain(key.ModAlt) {
		parts = append(parts, "Opt")
	}
	if m.Contain(key.ModShift) {
		parts = append(parts, "Shift")
	}
	if m.Contain(key.ModCommand) {
		parts = append(parts, "Cmd")
	}
	return parts
}

func macKeyName(n key.Name) string {
	switch n {
	case key.NameReturn, key.NameEnter:
		return "Return"
	case key.NameDeleteBackward:
		return "Delete"
	case key.NameDeleteForward:
		return "Forward Delete"
	}
	return keyGlyph(n)
}

func (c Chord) macWordsKeycap() (lead, name string) {
	var b strings.Builder
	for _, w := range macModWords(c.Mods) {
		b.WriteString(w + " ")
	}
	return b.String(), macKeyName(c.Name)
}

func (c Chord) AsMacWords() string  { return c.macWordsString() }
func (c Chord) AsMacGlyphs() string { return c.macString() }
