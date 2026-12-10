package keymap

import "gioui.org/io/key"

const NameInsert key.Name = "Insert"

type InsertKey int

const (
	NoInsert InsertKey = iota
	InsertCopy
	InsertPaste
)

func InsertEdit(e key.Event) InsertKey {
	if Current() != PC || e.State != key.Press || e.Name != NameInsert {
		return NoInsert
	}
	switch e.Modifiers {
	case key.ModCtrl:
		return InsertCopy
	case key.ModShift:
		return InsertPaste
	}
	return NoInsert
}

func (k Keymap) InsertAsCopy(e key.Event) key.Event {
	c := k.bindings[EditCopy]
	if InsertEdit(e) != InsertCopy || c.IsZero() || c.Prefix {
		return e
	}
	e.Name, e.Modifiers = c.Name, c.Mods
	return e
}

func InsertCopyFilter() key.Filter {
	return key.Filter{Name: NameInsert, Required: key.ModCtrl}
}
