package keymap

import "gioui.org/io/key"

func DismissKeys() []key.Name {
	if Current() == PC {
		return pcDismissKeys
	}
	return macDismissKeys
}

var (
	macDismissKeys = []key.Name{key.NameDeleteBackward}
	pcDismissKeys  = []key.Name{key.NameDeleteBackward, key.NameDeleteForward}
)

func Dismisses(e key.Event) bool {
	if e.State != key.Press || e.Modifiers != 0 {
		return false
	}
	for _, n := range DismissKeys() {
		if e.Name == n {
			return true
		}
	}
	return false
}
