package keyslist

import (
	"cmp"
	"slices"
	"strings"
	"unicode/utf8"

	"gioui.org/io/key"

	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/keytally"
)

type Cap struct {
	Text string
	Gap  bool
	Dots bool
}

type Row struct {
	ID      keymap.Action
	Actions []keymap.Action
	Label   string
	Group   string
	Scope   keymap.Scope
	Key     string
	Caps    []Cap
	Place   string
	Here    bool
	Find    string
	Head    bool
	HereKey string
	HereEnd bool
	text    string
	facts   keyFacts
}

type HereKey struct {
	Entry, Label string
	Caps         []Cap
	Action       keymap.Action
	Lit          bool
}

func Here(place string, keys []HereKey) []Row {
	if len(keys) == 0 {
		return nil
	}
	rows := []Row{{Head: true, Label: place, Here: true}}
	for _, k := range keys {
		r := Row{ID: k.Action, HereKey: k.Entry, Label: k.Label, Find: k.Label, Group: "Here", Caps: k.Caps, Here: k.Lit, text: "here " + strings.ToLower(place)}
		if k.Action != "" {
			r.Actions = []keymap.Action{k.Action}
		}
		var words []string
		for _, c := range k.Caps {
			if !c.Dots {
				words = append(words, c.Text)
			}
		}
		r.Key = strings.Join(words, " ")
		rows = append(rows, r)
	}
	rows[len(rows)-1].HereEnd = true
	return rows
}

func ChordCaps(km keymap.Keymap, c keymap.Chord) []Cap { return caps(km, c) }

type family struct {
	actions []keymap.Action
	label   string
	find    string
}

var families = []family{
	{keymap.SelectTabActions, "Select Tab 1–9", "Select Tab"},
	{keymap.SelectSpaceActions, "Select Space 1–9", "Select Space"},
}

var places = map[keymap.Scope]string{
	keymap.Terminal:     "in a terminal",
	keymap.Pane:         "in a tab",
	keymap.Spaces:       "in the Spaces list",
	keymap.Agents:       "in the Agents list",
	keymap.CommitWindow: "in the Commit window",
	keymap.Diff:         "in a diff",
	keymap.PullsWindow:  "in the Pull Requests window",
	keymap.Editor:       "in the editor",
	keymap.Trees:        "in a file tree",
	keymap.Markdown:     "in Markdown",
	keymap.Overview:     "in the Overview",
	keymap.Ship:         "in a Ship tab",
	keymap.Worktrees:    "on a worktree's row",
	keymap.Outlines:     "in a list that folds",
}

func Place(s keymap.Scope) string { return places[s] }

const doubleShift = "⇧⇧"

func Rows(km keymap.Keymap, here []keymap.Scope) []Row {
	folded := map[keymap.Action]family{}
	for _, f := range families {
		if foldable(km, f.actions) {
			for _, a := range f.actions {
				folded[a] = f
			}
		}
	}
	var rows []Row
	for _, info := range keymap.Actions {
		row := Row{ID: info.ID, Actions: []keymap.Action{info.ID}, Label: info.Label, Find: info.Label, Group: info.Group, Scope: info.Scope}
		switch f, ok := folded[info.ID]; {
		case ok && info.ID != f.actions[0]:
			continue
		case ok:
			first := km.Chord(info.ID)
			row.Actions, row.Label, row.Find = f.actions, f.label, f.find
			row.Key = km.Hint(info.ID) + " … 9"
			row.Caps = append(caps(km, first), Cap{Text: "…", Dots: true}, Cap{Text: "9"})
			row.facts = factsOf(row.Caps, chords(km, first)...)
			row.facts.keys = append(row.facts.keys, "2", "3", "4", "5", "6", "7", "8")
		case info.ID == keymap.SearchEverywhere:
			shift := keymap.Spell("⇧")
			row.Key = keymap.Spell(doubleShift)
			row.Caps = []Cap{{Text: shift}, {Text: shift}}
			row.facts = factsOf(row.Caps)
		default:
			c := km.Chord(info.ID)
			row.Key = km.Hint(info.ID)
			if row.Key == "" {
				continue
			}
			row.Caps = caps(km, c)
			row.facts = factsOf(row.Caps, chords(km, c)...)
		}
		row.Place = Place(info.Scope)
		row.Here = info.Scope == keymap.Global || slices.Contains(here, info.Scope)
		row.text = strings.ToLower(row.Group + " " + row.Place)
		rows = append(rows, row)
	}
	return rows
}

func chords(km keymap.Keymap, c keymap.Chord) []keymap.Chord {
	if c.Prefix {
		return []keymap.Chord{km.PrefixChord(), c}
	}
	return []keymap.Chord{c}
}

func foldable(km keymap.Keymap, actions []keymap.Action) bool {
	first := km.Chord(actions[0])
	for i, a := range actions {
		c := km.Chord(a)
		if c.IsZero() || c.Mods != first.Mods || c.Prefix != first.Prefix || string(c.Name) != string(rune('1'+i)) {
			return false
		}
	}
	return km.Hint(actions[0]) != ""
}

func caps(km keymap.Keymap, c keymap.Chord) []Cap {
	if !c.Prefix {
		return chordCaps(c)
	}
	out := chordCaps(km.PrefixChord())
	second := chordCaps(keymap.Chord{Mods: c.Mods, Name: c.Name})
	second[0].Gap = true
	return append(out, second...)
}

const macModifiers = "⌃⌥⇧⌘"

func chordCaps(c keymap.Chord) []Cap {
	s := c.String()
	var out []Cap
	if !keymap.KeyWords() {
		for {
			r, size := utf8.DecodeRuneInString(s)
			if size == 0 || size == len(s) || !strings.ContainsRune(macModifiers, r) {
				break
			}
			out = append(out, Cap{Text: s[:size]})
			s = s[size:]
		}
		return append(out, Cap{Text: s})
	}
	if s == "+" {
		return []Cap{{Text: s}}
	}
	parts := strings.Split(s, "+")
	if strings.HasSuffix(s, "++") {
		parts = append(parts[:len(parts)-2], "+")
	}
	for _, p := range parts {
		out = append(out, Cap{Text: p})
	}
	return out
}

var capModifiers = map[string]key.Modifiers{
	"⌃": key.ModCtrl, "Ctrl": key.ModCtrl,
	"⌥": key.ModAlt, "Alt": key.ModAlt, "Opt": key.ModAlt,
	"⇧": key.ModShift, "Shift": key.ModShift,
	"⌘": key.ModCommand, "Super": key.ModCommand, "Cmd": key.ModCommand,
}

var typedModifiers = map[string]key.Modifiers{
	"ctrl": key.ModCtrl, "control": key.ModCtrl, "⌃": key.ModCtrl,
	"alt": key.ModAlt, "opt": key.ModAlt, "option": key.ModAlt, "⌥": key.ModAlt,
	"shift": key.ModShift, "⇧": key.ModShift,
	"cmd": key.ModCommand, "command": key.ModCommand, "super": key.ModCommand, "⌘": key.ModCommand,
}

var keyAliases = map[key.Name]string{
	key.NameReturn:         "return enter",
	key.NameEnter:          "return enter",
	key.NameEscape:         "esc escape",
	key.NameDeleteBackward: "delete backspace",
	key.NameDeleteForward:  "forward delete",
	key.NameUpArrow:        "up arrow",
	key.NameDownArrow:      "down arrow",
	key.NameLeftArrow:      "left arrow",
	key.NameRightArrow:     "right arrow",
	key.NamePageUp:         "page up pageup",
	key.NamePageDown:       "page down pagedown",
}

type keyFacts struct {
	keys  []string
	words []string
	mods  key.Modifiers
	count map[key.Modifiers]int
}

func factsOf(cs []Cap, pressed ...keymap.Chord) keyFacts {
	f := keyFacts{count: map[key.Modifiers]int{}}
	for _, c := range cs {
		if c.Dots {
			continue
		}
		if m, ok := capModifiers[c.Text]; ok {
			f.mods |= m
			f.count[m]++
			continue
		}
		k := strings.ToLower(c.Text)
		f.keys = append(f.keys, k)
		f.words = append(f.words, strings.Fields(k)...)
	}
	for _, c := range pressed {
		f.words = append(f.words, strings.ToLower(string(c.Name)))
		f.words = append(f.words, strings.Fields(keyAliases[c.Name])...)
	}
	return f
}

type Hit struct {
	Row
	Marks []int
}

func Filter(rows []Row, query string) []Hit {
	ws := strings.Fields(strings.ToLower(query))
	typed := map[key.Modifiers]int{}
	var mods key.Modifiers
	for _, w := range ws {
		if m, ok := typedModifiers[w]; ok {
			typed[m]++
			mods |= m
		}
	}
	isLetter := func(w string) bool { return mods != 0 && len([]rune(w)) == 1 && typedModifiers[w] == 0 }
	keyTyped := slices.ContainsFunc(ws, isLetter)
	var out []Hit
rows:
	for _, r := range rows {
		if r.Head && len(ws) > 0 {
			continue
		}
		if keyTyped && r.facts.mods != mods {
			continue
		}
		for m, n := range typed {
			if r.facts.count[m] < n {
				continue rows
			}
		}
		label := strings.ToLower(r.Label)
		var marks []int
		for _, w := range ws {
			switch {
			case typedModifiers[w] != 0:
			case isLetter(w):
				if !slices.Contains(r.facts.keys, w) {
					continue rows
				}
			case strings.Contains(label, w):
				at := strings.Index(label, w)
				for i := at; i < at+len(w); i++ {
					marks = append(marks, i)
				}
			case strings.Contains(r.text, w), slices.Contains(r.facts.words, w):
			default:
				continue rows
			}
		}
		out = append(out, Hit{Row: r, Marks: marks})
	}
	return out
}

var Fixed = []keymap.Action{
	keymap.KeyboardShortcuts,
	keymap.NewWorktree, keymap.CloseTab, keymap.PreviousTab, keymap.NewTab,
	keymap.NextTab, keymap.ToggleSpaces, keymap.ToggleAgents, keymap.NavigateBack,
	keymap.Settings, keymap.NavigateForward, keymap.Push, keymap.SelectTab1,
	keymap.ToggleOverview, keymap.ToggleFiles, keymap.RecentTabs, keymap.ToggleConcierge,
	keymap.ReopenClosedTab, keymap.Switcher, keymap.NextBlocked, keymap.FindAction,
	keymap.GotoFile, keymap.FindInFiles, keymap.Commit, keymap.CreatePullRequest,
	keymap.SpaceSettings, keymap.NotificationHistory, keymap.Sandboxes,
}

func Shown(r Row, splits map[keymap.Action]keytally.Split) keytally.Split {
	var s keytally.Split
	for _, a := range r.Actions {
		s.Hand += splits[a].Hand
		s.Key += splits[a].Key
	}
	return s
}

func Order(rows []Row, splits map[keymap.Action]keytally.Split, weights map[keymap.Action]float64) []Row {
	shown := func(r Row) int {
		s := Shown(r, splits)
		return s.Hand + s.Key
	}
	weight := func(r Row) float64 {
		n := 0.0
		for _, a := range r.Actions {
			n += weights[a]
		}
		return n
	}
	fixed := func(r Row) int {
		if i := slices.Index(Fixed, r.ID); i >= 0 {
			return i
		}
		return len(Fixed)
	}
	out := slices.Clone(rows)
	slices.SortStableFunc(out, func(a, b Row) int {
		if sa, sb := shown(a), shown(b); sa != sb {
			return cmp.Compare(sb, sa)
		}
		if wa, wb := weight(a), weight(b); wa != wb {
			return cmp.Compare(wb, wa)
		}
		return fixed(a) - fixed(b)
	})
	return out
}
