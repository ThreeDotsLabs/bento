package ui

import (
	"slices"

	"gioui.org/io/key"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

type captureState struct {
	action   keymap.Action
	chord    keymap.Chord
	cleared  bool
	prefix   keymap.Chord
	awaiting bool
}

type captureOutcome int

const (
	captureContinue captureOutcome = iota
	captureAssign
	captureCancel
)

func (c *captureState) handle(e key.Event) captureOutcome {
	if e.State != key.Press {
		return captureContinue
	}
	ch, isKey := keymap.FromEvent(e)
	switch {
	case e.Name == key.NameEscape && e.Modifiers == 0:
		return captureCancel
	case c.awaiting:
		if isKey {
			ch.Prefix = true
			c.chord, c.awaiting = ch, false
		}
		return captureContinue
	case isKey && c.action != keymap.Prefix && !c.prefix.IsZero() && ch == c.prefix:
		c.chord, c.cleared, c.awaiting = keymap.Chord{}, false, true
		return captureContinue
	case (e.Name == key.NameReturn || e.Name == key.NameEnter) && e.Modifiers == 0:
		if c.chord.IsZero() && !c.cleared {
			return captureContinue
		}
		return captureAssign
	case e.Name == key.NameDeleteBackward && e.Modifiers == 0 && c.chord.IsZero():
		c.cleared = true
		return captureContinue
	}
	if isKey {
		c.chord, c.cleared = ch, false
	}
	return captureContinue
}

func (c *captureState) conflict(km keymap.Keymap) (keymap.Action, bool) {
	return km.Conflict(c.chord, c.action)
}

type switcherEntry struct {
	id                      string
	label                   string
	detail                  string
	tab                     bool
	dim                     bool
	dot                     bool
	status                  core.Status
	noAgent                 bool
	shell                   core.ShellTabMark
	open                    func()
	current                 bool
	ownFocus                bool
	glyph                   *tabGlyph
	file                    string
	head                    bool
	off                     bool
	line                    string
	inFront                 bool
	letter                  string
	ticked                  bool
	warn                    bool
	labelMarks, detailMarks []int
	strip                   stripGlyph
}

func (e switcherEntry) pickable() bool { return !e.head && !e.off }

func (u *UI) switcherEntries() []switcherEntry {
	var entries []switcherEntry
	for _, id := range u.docks.order {
		spec := &toolWindows[id]
		if spec.icon == nil || !u.toolWindowAvailable(id) {
			continue
		}
		entries = append(entries, switcherEntry{id: "tool:" + spec.key(), label: spec.title, detail: u.hint(spec.action), strip: spec.icon})
	}
	wt, ok := u.state.ActiveWorktree()
	if !ok {
		return entries
	}
	visited := func(id core.ID) int {
		for i, r := range u.state.Recent {
			if r.TabID == id && !r.Closed {
				return i
			}
		}
		return len(u.state.Recent)
	}
	tabs := slices.Clone(wt.Tabs)
	slices.SortStableFunc(tabs, func(a, b core.Tab) int { return visited(a.ID) - visited(b.ID) })
	for _, t := range tabs {
		if len(t.Panes) == 0 {
			continue
		}
		e := switcherEntry{id: "tab:" + string(t.ID), label: t.Title, detail: kindWord(tabKind(t)), tab: true}
		switch g, ok := u.tabGlyphFor(wt, t); {
		case ok && t.Kind() == core.PaneEditor:
			e.file = t.Active().Path
		case ok:
			e.glyph, e.file = &g, u.diffTabFile(wt, t)
		default:
			e.dot, e.status, e.noAgent = true, u.state.TabStatus(t.ID), tabKind(t) != core.PaneAgent
		}
		entries = append(entries, e)
	}
	return entries
}

func (u *UI) switcherStart(entries []switcherEntry) int {
	first := -1
	for i, e := range entries {
		if !e.tab {
			continue
		}
		if first < 0 {
			first = i
			if e.id != "tab:"+string(u.activeTabID()) {
				return i
			}
			continue
		}
		return i
	}
	return max(first, 0)
}
