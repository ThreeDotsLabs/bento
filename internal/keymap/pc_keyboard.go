package keymap

import (
	"strings"

	"gioui.org/io/key"
)

type pcKeyboard struct{}

func (pcKeyboard) platform() Platform { return PC }

func (pcKeyboard) presets() map[string]map[Action]Chord {
	base := jetbrainsPC()
	return map[string]map[Action]Chord{
		PresetJetBrains: base,
		PresetPrefix:    prefixOf(PC, base),
	}
}

func (pcKeyboard) chordString(c Chord) string { return c.pcString() }

func (pcKeyboard) shortcut() key.Modifiers    { return key.ModCtrl }
func (pcKeyboard) shortcutAlt() key.Modifiers { return key.ModCtrl }

func (pcKeyboard) terminalOwns(c Chord) bool {
	name := string(c.Name)
	letter := len(name) == 1 && name[0] >= 'A' && name[0] <= 'Z'
	word := c.Name == key.NameLeftArrow || c.Name == key.NameRightArrow
	switch c.Mods {
	case key.ModCtrl:
		return letter || word || c.Name == key.NameSpace || c.Name == key.NameReturn || len(name) == 1 && strings.Contains(`[]\/`, name)
	case key.ModAlt:
		return letter || word || name == "." || c.Name == key.NameDeleteBackward
	}
	return false
}

func (pcKeyboard) textOwns(c Chord) bool {
	if c.Mods&^key.ModShift != key.ModCtrl {
		return false
	}
	switch c.Name {
	case "A", "C", "V", "X", "Y":
		return c.Mods == key.ModCtrl
	case "Z":
		return true
	}
	return false
}

func (pcKeyboard) spell(s string) string { return pcWords.spell(s) }

var pcWords = keyWords{
	mods:  map[rune]string{'⌘': "Ctrl", '⌃': "Ctrl", '⌥': "Alt", '⇧': "Shift"},
	order: []string{"Ctrl", "Alt", "Shift"},
	keys:  map[rune]string{'↩': "Enter", '⌫': "Backspace"},
	enter: "Enter",
}

type keyWords struct {
	mods  map[rune]string
	order []string
	keys  map[rune]string
	enter string
}

func (w keyWords) spell(s string) string {
	if !strings.ContainsAny(s, "⌘⌥⌃⇧↩⌫") {
		return s
	}
	rs := []rune(s)
	var b strings.Builder
	for i := 0; i < len(rs); {
		var mods []string
		j := i
		for j < len(rs) {
			m, ok := w.mods[rs[j]]
			if !ok {
				break
			}
			if !contains(mods, m) {
				mods = append(mods, m)
			}
			j++
		}
		if len(mods) == 0 {
			if k, ok := w.keys[rs[i]]; ok {
				b.WriteString(k)
			} else {
				b.WriteRune(rs[i])
			}
			i++
			continue
		}
		keyWord, n := w.spellKey(rs[j:])
		if n == 0 {
			for k := i; k < j; k++ {
				if k > i {
					b.WriteString(" ")
				}
				b.WriteString(w.mods[rs[k]])
			}
			i = j
			continue
		}
		b.WriteString(strings.Join(w.orderMods(mods), "+") + "+" + keyWord)
		i = j + n
	}
	return b.String()
}

func contains(ss []string, s string) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}

func (w keyWords) orderMods(mods []string) []string {
	var out []string
	for _, m := range w.order {
		if contains(mods, m) {
			out = append(out, m)
		}
	}
	return out
}

func (w keyWords) spellKey(rs []rune) (string, int) {
	if len(rs) == 0 || rs[0] == ' ' {
		return "", 0
	}
	if k, ok := w.keys[rs[0]]; ok {
		return k, 1
	}
	if rs[0] == '-' && strings.HasPrefix(strings.ToLower(string(rs[1:])), "click") {
		return "click", 6
	}
	n := 0
	for n < len(rs) && (rs[n] >= 'a' && rs[n] <= 'z' || rs[n] >= 'A' && rs[n] <= 'Z' || rs[n] >= '0' && rs[n] <= '9') {
		n++
	}
	if n > 1 {
		word := string(rs[:n])
		if strings.EqualFold(word, "return") {
			word = w.enter
		}
		return word, n
	}
	return string(rs[0]), 1
}

func (pcKeyboard) asMacEditing(e key.Event) key.Event {
	switch InsertEdit(key.Event{Name: e.Name, Modifiers: e.Modifiers, State: key.Press}) {
	case InsertCopy:
		e.Name, e.Modifiers = "C", key.ModCommand
		return e
	case InsertPaste:
		e.Name, e.Modifiers = "V", key.ModCommand
		return e
	}
	if e.Modifiers&^key.ModShift != key.ModCtrl {
		return e
	}
	shift := e.Modifiers & key.ModShift
	switch e.Name {
	case key.NameLeftArrow, key.NameRightArrow, key.NameDeleteBackward, key.NameDeleteForward:
		e.Modifiers = key.ModAlt | shift
	case key.NameHome:
		e.Name, e.Modifiers = key.NameUpArrow, key.ModCommand|shift
	case key.NameEnd:
		e.Name, e.Modifiers = key.NameDownArrow, key.ModCommand|shift
	default:
		if len(e.Name) == 1 {
			e.Modifiers = key.ModCommand | shift
		}
	}
	return e
}
