package keymap

import (
	"fmt"
	"sort"
	"strings"

	"gioui.org/io/key"
)

type Action string

type Scope int

const (
	Global Scope = iota
	Terminal
	Spaces
	Agents
	Pane
	CommitWindow
	Diff
	PullsWindow
	Editor
	Trees
	Markdown
	Overview
	Ship
	Worktrees
	Outlines
)

func (s Scope) String() string {
	switch s {
	case Global:
		return "Global"
	case Terminal:
		return "Terminal"
	case Spaces:
		return "Spaces"
	case Agents:
		return "Agents"
	case Pane:
		return "Pane"
	case CommitWindow:
		return "Commit"
	case Diff:
		return "Diff"
	case PullsWindow:
		return "Pull Requests"
	case Editor:
		return "Editor"
	case Trees:
		return "File Trees"
	case Markdown:
		return "Markdown"
	case Overview:
		return "Overview"
	case Ship:
		return "Ship"
	case Worktrees:
		return "Worktrees"
	case Outlines:
		return "Outlines"
	}
	return ""
}

type Info struct {
	ID    Action
	Label string
	Group string
	Scope Scope
}

type Chord struct {
	Mods   key.Modifiers
	Name   key.Name
	Prefix bool
}

const prefixToken = "prefix "

func (c Chord) IsZero() bool { return c.Name == "" }

func (c Chord) Matches(e key.Event) bool {
	if c.IsZero() || e.State != key.Press {
		return false
	}
	if e.Modifiers != c.Mods {
		return false
	}
	name := string(e.Name)
	if c.Mods.Contain(key.ModShift) {
		if base, ok := shiftedToBase[name]; ok {
			name = base
		}
	}
	return strings.EqualFold(name, string(c.Name))
}

func (c Chord) Filters() []key.Filter {
	return c.AppendFilters(nil)
}

func (c Chord) AppendFilters(dst []key.Filter) []key.Filter {
	if c.IsZero() || c.Prefix {
		return dst
	}
	dst = append(dst, key.Filter{Name: c.Name, Required: c.Mods})
	if c.Mods.Contain(key.ModShift) {
		if shifted, ok := baseToShifted[string(c.Name)]; ok {
			dst = append(dst, key.Filter{Name: key.Name(shifted), Required: c.Mods})
		}
	}
	return dst
}

var baseToShifted = map[string]string{
	"`": "~", "1": "!", "2": "@", "3": "#", "4": "$", "5": "%", "6": "^", "7": "&", "8": "*", "9": "(", "0": ")",
	"-": "_", "=": "+", "[": "{", "]": "}", "\\": "|", ";": ":", "'": "\"", ",": "<", ".": ">", "/": "?",
}

var shiftedToBase = func() map[string]string {
	m := map[string]string{}
	for base, shifted := range baseToShifted {
		m[shifted] = base
	}
	return m
}()

func (c Chord) String() string {
	if c.IsZero() {
		return ""
	}
	if c.Mods == key.ModShift {
		if typed, ok := baseToShifted[string(c.Name)]; ok {
			return typed
		}
	}
	return active.chordString(c)
}

func (c Chord) macString() string {
	var b strings.Builder
	if c.Mods.Contain(key.ModCtrl) {
		b.WriteString("⌃")
	}
	if c.Mods.Contain(key.ModAlt) {
		b.WriteString("⌥")
	}
	if c.Mods.Contain(key.ModShift) {
		b.WriteString("⇧")
	}
	if c.Mods.Contain(key.ModCommand) {
		b.WriteString("⌘")
	}
	b.WriteString(keyGlyph(c.Name))
	return b.String()
}

func (c Chord) pcString() string {
	var parts []string
	if c.Mods.Contain(key.ModCtrl) {
		parts = append(parts, "Ctrl")
	}
	if c.Mods.Contain(key.ModAlt) {
		parts = append(parts, "Alt")
	}
	if c.Mods.Contain(key.ModShift) {
		parts = append(parts, "Shift")
	}
	if c.Mods.Contain(key.ModCommand) {
		parts = append(parts, "Super")
	}
	return strings.Join(append(parts, pcKeyName(c.Name)), "+")
}

func pcKeyName(n key.Name) string {
	switch n {
	case key.NameReturn, key.NameEnter:
		return "Enter"
	case key.NameDeleteBackward:
		return "Backspace"
	case key.NameDeleteForward:
		return "Delete"
	case key.NamePageUp:
		return "PageUp"
	case key.NamePageDown:
		return "PageDown"
	}
	return keyGlyph(n)
}

func (c Chord) Encode() string {
	if c.IsZero() {
		return ""
	}
	if c.Prefix {
		return prefixToken + Chord{Mods: c.Mods, Name: c.Name}.Encode()
	}
	var parts []string
	if c.Mods.Contain(key.ModCtrl) {
		parts = append(parts, "ctrl")
	}
	if c.Mods.Contain(key.ModAlt) {
		parts = append(parts, "alt")
	}
	if c.Mods.Contain(key.ModShift) {
		parts = append(parts, "shift")
	}
	if c.Mods.Contain(key.ModCommand) {
		parts = append(parts, "cmd")
	}
	parts = append(parts, string(c.Name))
	return strings.Join(parts, "+")
}

func Parse(s string) (Chord, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return Chord{}, nil
	}
	if strings.EqualFold(s, strings.TrimSpace(prefixToken)) {
		return Chord{}, fmt.Errorf("keymap: prefix chord %q needs one key", s)
	}
	if len(s) > len(prefixToken) && strings.EqualFold(s[:len(prefixToken)], prefixToken) {
		c, err := Parse(s[len(prefixToken):])
		if err != nil {
			return Chord{}, err
		}
		if c.IsZero() || c.Prefix {
			return Chord{}, fmt.Errorf("keymap: prefix chord %q needs one key", s)
		}
		c.Prefix = true
		return c, nil
	}
	parts := strings.Split(s, "+")
	if strings.HasSuffix(s, "++") {
		parts = append(parts[:len(parts)-2], "+")
	}
	var c Chord
	for i, p := range parts {
		last := i == len(parts)-1
		switch strings.ToLower(p) {
		case "ctrl", "control":
			c.Mods |= key.ModCtrl
		case "alt", "opt", "option":
			c.Mods |= key.ModAlt
		case "shift":
			c.Mods |= key.ModShift
		case "cmd", "command", "meta", "super":
			c.Mods |= key.ModCommand
		default:
			if !last {
				return Chord{}, fmt.Errorf("keymap: unknown modifier %q in %q", p, s)
			}
			c.Name = normalizeName(p)
		}
	}
	if c.Name == "" {
		return Chord{}, fmt.Errorf("keymap: chord %q has no key", s)
	}
	return c, nil
}

func FromEvent(e key.Event) (Chord, bool) {
	switch e.Name {
	case key.NameShift, key.NameCtrl, key.NameAlt, key.NameCommand, key.NameSuper, "":
		return Chord{}, false
	}
	name := string(e.Name)
	if e.Modifiers.Contain(key.ModShift) {
		if base, ok := shiftedToBase[name]; ok {
			name = base
		}
	}
	return Chord{Mods: e.Modifiers, Name: normalizeName(name)}, true
}

func normalizeName(s string) key.Name {
	if len(s) == 1 {
		return key.Name(strings.ToUpper(s))
	}
	switch strings.ToLower(s) {
	case "esc", "escape":
		return key.NameEscape
	case "enter", "return":
		return key.NameReturn
	case "tab":
		return key.NameTab
	case "space":
		return key.NameSpace
	case "backspace", "delete":
		return key.NameDeleteBackward
	case "forwarddelete", "del":
		return key.NameDeleteForward
	case "up":
		return key.NameUpArrow
	case "down":
		return key.NameDownArrow
	case "left":
		return key.NameLeftArrow
	case "right":
		return key.NameRightArrow
	case "home":
		return key.NameHome
	case "end":
		return key.NameEnd
	case "pageup":
		return key.NamePageUp
	case "pagedown":
		return key.NamePageDown
	}
	return key.Name(s)
}

func keyGlyph(n key.Name) string {
	switch n {
	case key.NameEscape:
		return "Esc"
	case key.NameReturn, key.NameEnter:
		return "↩"
	case key.NameTab:
		return "Tab"
	case key.NameSpace:
		return "Space"
	case key.NameDeleteBackward:
		return "⌫"
	case key.NameDeleteForward:
		return "⌦"
	case key.NameUpArrow:
		return "↑"
	case key.NameDownArrow:
		return "↓"
	case key.NameLeftArrow:
		return "←"
	case key.NameRightArrow:
		return "→"
	case key.NameHome:
		return "Home"
	case key.NameEnd:
		return "End"
	case key.NamePageUp:
		return "Page Up"
	case key.NamePageDown:
		return "Page Down"
	}
	return string(n)
}

type Keymap struct {
	Preset   string
	bindings map[Action]Chord
}

func Resolve(preset string, overrides map[string]string) Keymap {
	p, ok := Presets[preset]
	if !ok {
		preset, p = DefaultPreset, Presets[DefaultPreset]
	}
	km := Keymap{Preset: preset, bindings: map[Action]Chord{}}
	for a, c := range p {
		km.bindings[a] = c
	}
	for a, s := range overrides {
		if _, old := renamedTo(a); old {
			continue
		}
		c, err := Parse(s)
		if err != nil || Action(a) == Prefix && c.Prefix {
			continue
		}
		km.bindings[Action(a)] = c
	}
	taken := map[Action]bool{}
	for _, r := range Renamed {
		s, ok := overrides[r.Old]
		if _, own := overrides[string(r.Now)]; !ok || own || taken[r.Now] {
			continue
		}
		if c, err := Parse(s); err == nil && !c.IsZero() {
			km.bindings[r.Now], taken[r.Now] = c, true
		}
	}
	return km
}

var Renamed = []struct {
	Old string
	Now Action
}{
	{"worktree.updatePull", Update},
	{"worktree.updateRebase", Update},
	{"worktree.updateMerge", Update},
}

func renamedTo(a string) (Action, bool) {
	for _, r := range Renamed {
		if r.Old == a {
			return r.Now, true
		}
	}
	return "", false
}

func (k Keymap) Chord(a Action) Chord { return k.bindings[a] }

func (k Keymap) PrefixChord() Chord { return k.bindings[Prefix] }

func (k Keymap) Hint(a Action) string { return k.Format(k.bindings[a]) }

func (k Keymap) Format(c Chord) string {
	if !c.Prefix {
		return c.String()
	}
	p := k.PrefixChord()
	if p.IsZero() || c.IsZero() {
		return ""
	}
	return p.String() + " " + c.String()
}

func (k Keymap) Match(e key.Event, scopes ...Scope) (Action, bool) {
	return k.match(e, false, scopes)
}

func (k Keymap) MatchPrefixed(e key.Event, scopes ...Scope) (Action, bool) {
	return k.match(e, true, scopes)
}

func (k Keymap) match(e key.Event, prefixed bool, scopes []Scope) (Action, bool) {
	if e.State != key.Press {
		return "", false
	}
	for _, s := range append(append([]Scope{}, scopes...), Global) {
		for _, info := range Actions {
			if info.Scope != s {
				continue
			}
			if c := k.bindings[info.ID]; c.Prefix == prefixed && c.Matches(e) {
				return info.ID, true
			}
		}
	}
	return "", false
}

func (k Keymap) Conflict(chord Chord, except Action) (Action, bool) {
	if chord.IsZero() {
		return "", false
	}
	scope := Global
	for _, info := range Actions {
		if info.ID == except {
			scope = info.Scope
		}
	}
	for _, info := range Actions {
		if info.ID == except || k.bindings[info.ID] != chord {
			continue
		}
		if info.Scope == scope {
			return info.ID, true
		}
	}
	return "", false
}

func (k Keymap) Filters(scopes ...Scope) []key.Filter {
	allowed := map[Scope]bool{Global: true}
	for _, s := range scopes {
		allowed[s] = true
	}
	var out []key.Filter
	for _, info := range Actions {
		if c := k.bindings[info.ID]; allowed[info.Scope] && !c.IsZero() {
			out = append(out, c.Filters()...)
		}
	}
	return out
}

func (k Keymap) IsDefault(a Action) bool {
	return k.bindings[a] == Presets[k.Preset][a]
}

func Groups() []string {
	seen := map[string]bool{}
	var out []string
	for _, info := range Actions {
		if !seen[info.Group] {
			seen[info.Group] = true
			out = append(out, info.Group)
		}
	}
	return out
}

func InGroup(group string) []Info {
	var out []Info
	for _, info := range Actions {
		if info.Group == group {
			out = append(out, info)
		}
	}
	return out
}

func Lookup(a Action) (Info, bool) {
	for _, info := range Actions {
		if info.ID == a {
			return info, true
		}
	}
	return Info{}, false
}

func PresetNames() []string {
	names := make([]string, 0, len(Presets))
	for n := range Presets {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}
