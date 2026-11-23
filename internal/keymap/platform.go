package keymap

import (
	"runtime"

	"gioui.org/io/key"
)

type Platform int

const (
	Mac Platform = iota
	PC
)

type keyboard interface {
	platform() Platform
	presets() map[string]map[Action]Chord
	chordString(c Chord) string
	terminalOwns(c Chord) bool
	textOwns(c Chord) bool
	spell(s string) string
	asMacEditing(e key.Event) key.Event
	shortcut() key.Modifiers
	shortcutAlt() key.Modifiers
}

func keyboardFor(p Platform) keyboard {
	if p == PC {
		return pcKeyboard{}
	}
	return macKeyboard{}
}

func platformOf(goos string) Platform {
	if goos == "darwin" {
		return Mac
	}
	return PC
}

var active = keyboardFor(platformOf(runtime.GOOS))

func Current() Platform { return active.platform() }

func UsePlatform(p Platform) (restore func()) {
	prev := active
	use(keyboardFor(p))
	return func() { use(prev) }
}

func use(k keyboard) {
	active, Presets = k, k.presets()
	key.ModShortcut = k.shortcut()
	key.ModShortcutAlt = k.shortcutAlt()
}

func PresetsFor(p Platform) map[string]map[Action]Chord {
	return keyboardFor(p).presets()
}

func TerminalOwns(c Chord) bool {
	if c.IsZero() || c.Prefix {
		return false
	}
	return active.terminalOwns(c)
}

func (k Keymap) LeftToTerminal(a Action) bool {
	switch a {
	case Prefix, TerminalFind, UndoClose:
		return false
	}
	return TerminalOwns(k.bindings[a])
}

func TextOwns(c Chord) bool {
	if c.Prefix {
		return false
	}
	return active.textOwns(c)
}

func Spell(s string) string { return active.spell(s) }

func Shortcut() key.Modifiers { return active.shortcut() }

func AsMacEditing(e key.Event) key.Event { return active.asMacEditing(e) }

type macKeyboard struct{}

func (macKeyboard) platform() Platform { return Mac }

func (macKeyboard) presets() map[string]map[Action]Chord {
	return map[string]map[Action]Chord{
		PresetJetBrains: jetbrains,
		PresetPrefix:    prefixOf(Mac, jetbrains),
	}
}

func (macKeyboard) chordString(c Chord) string         { return c.macString() }
func (macKeyboard) terminalOwns(Chord) bool            { return false }
func (macKeyboard) textOwns(Chord) bool                { return false }
func (macKeyboard) spell(s string) string              { return s }
func (macKeyboard) asMacEditing(e key.Event) key.Event { return e }

func (macKeyboard) shortcut() key.Modifiers    { return key.ModCommand }
func (macKeyboard) shortcutAlt() key.Modifiers { return key.ModAlt }
