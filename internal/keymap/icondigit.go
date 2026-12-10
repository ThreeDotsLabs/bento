package keymap

import "gioui.org/io/key"

func (k Keymap) IconDigit(a Action) string {
	c := k.bindings[a]
	if c.IsZero() || c.Prefix || len(c.Name) != 1 || c.Name[0] < '0' || c.Name[0] > '9' {
		return ""
	}
	switch c.Mods {
	case key.ModCtrl, key.ModAlt, key.ModCommand, key.ModSuper:
		return string(c.Name)
	}
	return ""
}
