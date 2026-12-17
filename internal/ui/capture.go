package ui

import (
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

func (u *UI) switcherEntries() []uiview.SwitcherEntry {
	var entries []uiview.SwitcherEntry
	for _, id := range u.docks.order {
		spec := &toolWindows[id]
		if !u.buttonStands(&u.docks, id) {
			continue
		}
		entries = append(entries, uiview.SwitcherEntry{Id: "tool:" + spec.key(), Label: u.windowTitle(id), Detail: u.Hint(u.windowKey(id)), Strip: u.stripGlyph(id)})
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
		e := uiview.SwitcherEntry{Id: "tab:" + string(t.ID), Label: t.Title, Detail: kindWord(windowview.TabKind(t)), Tab: true}
		switch g, ok := u.tabGlyphFor(wt, t); {
		case ok && t.Kind() == core.PaneEditor:
			e.File = t.Active().Path
		case ok:
			e.Glyph, e.File = &g, u.diffTabFile(wt, t)
		default:
			e.Dot, e.Status, e.NoAgent = true, u.state.TabStatus(t.ID), windowview.TabKind(t) != core.PaneAgent
		}
		entries = append(entries, e)
	}
	return entries
}

func (u *UI) switcherStart(entries []uiview.SwitcherEntry) int {
	first := -1
	for i, e := range entries {
		if !e.Tab {
			continue
		}
		if first < 0 {
			first = i
			if e.Id != "tab:"+string(u.activeTabID()) {
				return i
			}
			continue
		}
		return i
	}
	return max(first, 0)
}
