package keymap

import (
	"strings"

	"gioui.org/io/key"
)

func HeldModifier() key.Modifiers {
	mods, _ := active.held()
	return mods
}

func HeldKey() key.Name {
	_, name := active.held()
	return name
}

func HeldWord() string {
	switch HeldKey() {
	case key.NameCommand:
		if macKeyWords.Load() {
			return "Cmd"
		}
		return "⌘"
	case key.NameAlt:
		return "Alt"
	case key.NameCtrl:
		return "Ctrl"
	}
	return string(HeldKey())
}

type Keycap struct {
	Lead  string
	Key   string
	Whole bool
}

func (c Keycap) IsZero() bool { return c.Key == "" }

func (c Keycap) String() string { return c.Lead + c.Key }

func (k Keymap) HeldKeycapWith(a Action, more key.Modifiers) Keycap {
	if more == 0 {
		return k.HeldKeycap(a)
	}
	c := k.bindings[a]
	held := HeldModifier() | more
	if c.IsZero() || c.Prefix || !c.Mods.Contain(held) {
		return Keycap{}
	}
	c.Mods &^= held
	lead, name := active.keycap(c)
	return Keycap{Lead: lead, Key: name}
}

func (k Keymap) HeldKeycap(a Action) Keycap {
	c := k.bindings[a]
	if c.IsZero() {
		return Keycap{}
	}
	if c.Prefix {
		p := k.PrefixChord()
		if p.IsZero() {
			return Keycap{}
		}
		lead, name := active.keycap(p)
		lead += name + " "
		c.Prefix = false
		if _, typed := baseToShifted[string(c.Name)]; c.Mods == key.ModShift && typed {
			return Keycap{Lead: lead, Key: c.String(), Whole: true}
		}
		more, name := active.keycap(c)
		return Keycap{Lead: lead + more, Key: name, Whole: true}
	}
	held := HeldModifier()
	if c.Mods.Contain(held) {
		c.Mods &^= held
		lead, name := active.keycap(c)
		return Keycap{Lead: lead, Key: name}
	}
	if c.Mods&(key.ModCtrl|key.ModAlt|key.ModCommand|key.ModSuper) == 0 {
		return Keycap{}
	}
	lead, name := active.keycap(c)
	return Keycap{Lead: lead, Key: name, Whole: true}
}

func (macKeyboard) keycap(c Chord) (lead, name string) {
	if macKeyWords.Load() {
		return c.macWordsKeycap()
	}
	return "", c.macString()
}

func (macKeyboard) held() (key.Modifiers, key.Name) { return key.ModCommand, key.NameCommand }

func (pcKeyboard) keycap(c Chord) (lead, name string) {
	var b strings.Builder
	if c.Mods.Contain(key.ModCtrl) {
		b.WriteString("Ctrl ")
	}
	if c.Mods.Contain(key.ModAlt) {
		b.WriteString("Alt ")
	}
	if c.Mods.Contain(key.ModShift) {
		b.WriteString("Shift ")
	}
	if c.Mods.Contain(key.ModCommand) {
		b.WriteString("Super ")
	}
	return b.String(), pcKeyName(c.Name)
}

func (pcKeyboard) held() (key.Modifiers, key.Name) { return key.ModAlt, key.NameAlt }

func HeldKeysLabel() string { return "Keys while " + HeldWord() + " is held" }

func HeldKeysLine() string {
	return "Hold " + HeldWord() + " for half a second and each button shows its key on it."
}
