package keymap

import "gioui.org/io/key"

func KeyWord(n key.Name) string {
	if Current() == PC {
		return pcKeyName(n)
	}
	if macKeyWords.Load() {
		return macKeyName(n)
	}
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
