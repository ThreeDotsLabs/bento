package ui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/search/fuzzy"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const recentVisibleRows = 15

func (u *UI) openRecentTabs() {
	entries := u.recentEntries()
	selected := 0
	here := u.activeTabID()
	if u.overviewOpen() {
		here = u.state.ShownTab()
	}
	if len(entries) > 1 && (entries[0].current || entries[0].id == "tab:"+string(here)) {
		selected = 1
	}
	u.openPopup(popupState{kind: popupRecent, entries: entries, recentAll: entries, selected: selected})
	u.popup.query.SingleLine, u.popup.query.Submit = true, true
}

const recentPlaceholder = "Type to filter · title, space, worktree, path · Space first for a number"

func (p *popupState) recentNumberHint() string {
	if p.query.Text() == "" {
		return "1–9"
	}
	return keymap.Chord{Mods: recentNumberMods, Name: "1"}.String() + "–9"
}

func (u *UI) openRecentNumber(e key.Event) bool {
	switch {
	case u.popup.kind == popupRecent && u.popup.selectNumber(e, recentNumberMods):
		u.activateRecentTab()
	case u.popup.kind == popupOverviewNew && u.popup.selectNumber(e, recentNumberMods):
		u.activateOverviewNew()
	default:
		return false
	}
	return true
}

func (p *popupState) clearRecentQuery() bool {
	if p.kind != popupRecent || p.query.Text() == "" {
		return false
	}
	p.query.SetText("")
	p.entries, p.selected, p.scroll = p.recentAll, 0, 0
	return true
}

func filterRecent(all []switcherEntry, query string) []switcherEntry {
	var words []*fuzzy.Filter
	for _, w := range strings.Fields(query) {
		words = append(words, fuzzy.NewFilter(w))
	}
	if len(words) == 0 {
		return all
	}
	var named, rest []switcherEntry
entries:
	for _, e := range all {
		e.labelMarks, e.detailMarks = nil, nil
		for _, w := range words {
			label, detail := inOneWord(w, e.label), inOneWord(w, e.detail)
			if len(label)+len(detail) == 0 {
				continue entries
			}
			e.labelMarks = append(e.labelMarks, label...)
			e.detailMarks = append(e.detailMarks, detail...)
		}
		if len(e.labelMarks) > 0 {
			named = append(named, e)
		} else {
			rest = append(rest, e)
		}
	}
	return append(named, rest...)
}

func (u *UI) activeTabID() core.ID {
	t, _ := u.state.ActiveTab()
	return t.ID
}

func (u *UI) cardOfTab(id core.ID) (core.ID, bool) {
	_, t, ok := u.tabByID(id)
	if !ok {
		return "", false
	}
	if p, ok := t.ActivePane(); ok {
		if _, ok := u.state.AgentForPane(p.ID); ok {
			return p.ID, true
		}
	}
	for _, p := range t.Panes {
		if _, ok := u.state.AgentForPane(p.ID); ok {
			return p.ID, true
		}
	}
	return "", false
}

func (u *UI) recentEntries() []switcherEntry {
	type place struct {
		sp  core.Space
		wt  core.Worktree
		tab core.Tab
	}
	open := map[core.ID]place{}
	var order []core.ID
	worktrees := map[core.ID]place{}
	for _, sp := range u.state.Spaces {
		for _, wt := range sp.Worktrees {
			worktrees[wt.ID] = place{sp: sp, wt: wt}
			for _, t := range wt.Tabs {
				if len(t.Panes) == 0 {
					continue
				}
				if k := t.Kind(); !core.IsPlace(k) || core.PlaceByContent(k) {
					continue
				}
				open[t.ID] = place{sp: sp, wt: wt, tab: t}
				order = append(order, t.ID)
			}
		}
	}
	var entries []switcherEntry
	var ats []time.Time
	listed := map[core.ID]bool{}
	openEntry := func(p place) switcherEntry {
		return switcherEntry{
			id:      "tab:" + string(p.tab.ID),
			label:   p.tab.Title,
			detail:  recentDetail(tabKind(p.tab), p.sp, p.wt, false),
			tab:     true,
			dot:     true,
			status:  u.state.TabStatus(p.tab.ID),
			noAgent: tabKind(p.tab) != core.PaneAgent,
			shell:   p.tab.ShellMark(u.now),
		}
	}
	for _, r := range u.state.Recent {
		if core.PlaceByContent(r.Kind) {
			if p, ok := worktrees[r.WorktreeID]; ok {
				entries = append(entries, u.recentViewEntry(r, p.sp, p.wt))
				ats = append(ats, r.At)
			}
			continue
		}
		if p, ok := open[r.TabID]; ok {
			entries = append(entries, openEntry(p))
			ats = append(ats, r.At)
			listed[r.TabID] = true
			continue
		}
		p, ok := worktrees[r.WorktreeID]
		if !ok || !u.state.CanReopen(r) {
			continue
		}
		entries = append(entries, switcherEntry{
			id:      "closed:" + string(r.TabID),
			label:   r.Title,
			detail:  u.recentClosedDetail(r, p.sp, p.wt),
			tab:     true,
			dim:     true,
			dot:     true,
			noAgent: true,
		})
		ats = append(ats, r.At)
	}
	for _, id := range order {
		if !listed[id] {
			entries = append(entries, openEntry(open[id]))
			ats = append(ats, time.Time{})
		}
	}
	return u.withRemoved(entries, ats)
}

const recentRemovedFrom = 2

const recentRemovedBranch = 22

func (u *UI) withRemoved(entries []switcherEntry, ats []time.Time) []switcherEntry {
	for _, r := range u.state.Recoverable() {
		e := u.removedEntry(r)
		at := len(entries)
		for i := recentRemovedFrom; i < len(entries); i++ {
			if ats[i].Before(r.At) {
				at = i
				break
			}
		}
		at = min(max(at, min(recentRemovedFrom, len(entries))), len(entries))
		entries = slices.Insert(entries, at, e)
		ats = slices.Insert(ats, at, r.At)
	}
	return entries
}

func (u *UI) removedEntry(r core.RemovedWorktree) switcherEntry {
	by := r.By
	if by == "" {
		by = "by you"
	}
	when := ago(u.now, r.At)
	if when == "" {
		when = "just now"
	}
	id := r.Worktree.ID
	return switcherEntry{
		id:      "removed:" + string(id),
		label:   r.Title(),
		detail:  truncateRunes(r.Worktree.DisplayName(), recentRemovedBranch) + " · removed " + by + ", " + when + " · ↩ brings it back",
		tab:     true,
		dim:     true,
		dot:     true,
		noAgent: true,
		open:    func() { u.sink.Push(core.UndoRemove{ID: id}) },
	}
}

func (u *UI) recentViewEntry(r core.RecentTab, sp core.Space, wt core.Worktree) switcherEntry {
	e := switcherEntry{
		label:   r.Title,
		tab:     true,
		dot:     true,
		noAgent: true,
	}
	active, _ := u.state.ActiveTab()
	onScreen := u.state.ActiveWorktreeID == wt.ID && len(active.Panes) > 0
	switch r.Kind {
	case core.PaneDiff:
		e.id = fmt.Sprintf("diff:%s:%d:%s", wt.ID, r.PR, r.Path)
		e.detail = "diff · " + r.Path + " · " + sp.Name + " / " + wt.DisplayName()
		g := u.changesGlyph()
		switch {
		case r.Branch:
			e.id = fmt.Sprintf("branch-diff:%s:%s", wt.ID, r.Path)
			e.detail = "branch diff · " + r.Path + " · " + sp.Name + " / " + wt.DisplayName()
			g = u.branchGlyph()
		case r.PR > 0:
			g = u.prGlyph(wt.ID, r.PR)
		}
		e.glyph = &g
		e.file = r.Path
		shown, shownPR, shownBranch := wt.Changes.Selected, 0, false
		switch {
		case wt.PR.Branch.InDiff && wt.PR.Branch.Open:
			shown, shownBranch = wt.PR.Branch.Selected, true
		case wt.PR.InDiff && wt.PR.Number > 0:
			shown, shownPR = wt.PR.Selected, wt.PR.Number
		}
		e.current = onScreen && active.Kind() == core.PaneDiff && shown == r.Path && shownPR == r.PR && shownBranch == r.Branch
		e.open = func() {
			if wt.ID != u.state.ActiveWorktreeID {
				u.sink.Push(core.OpenWorktree{ID: wt.ID})
			}
			if r.Branch {
				if !wt.PR.Branch.Open {
					u.sink.Push(core.OpenBranchReview{WorktreeID: wt.ID})
				}
				u.sink.Push(core.SelectBranchFile{WorktreeID: wt.ID, Path: r.Path, Open: true})
				return
			}
			if r.PR == 0 {
				u.sink.Push(core.SelectChange{WorktreeID: wt.ID, Path: r.Path, Open: true})
				return
			}
			if wt.PR.Number != r.PR {
				u.sink.Push(core.OpenPR{WorktreeID: wt.ID, Number: r.PR})
			}
			u.sink.Push(core.SelectPRFile{WorktreeID: wt.ID, Path: r.Path, Open: true})
		}
	case core.PaneEditor:
		e.id = fmt.Sprintf("editor:%s:%s", wt.ID, r.Path)
		e.file = r.Path
		e.dot = false
		e.detail = "editor · " + r.Path + " · " + sp.Name + " / " + wt.DisplayName()
		for _, t := range u.state.EditorTabs(wt.ID) {
			if t.Active().Path == r.Path {
				e.current = onScreen && active.ID == t.ID
			}
		}
		e.open = func() {
			if wt.ID != u.state.ActiveWorktreeID {
				u.sink.Push(core.OpenWorktree{ID: wt.ID})
			}
			u.sink.Push(core.OpenFile{WorktreeID: wt.ID, Path: r.Path})
		}
	case core.PanePR:
		e.id = fmt.Sprintf("pr:%s:%d", wt.ID, r.PR)
		g := u.prGlyph(wt.ID, r.PR)
		e.glyph = &g
		pr, _ := u.knownPR(wt.ID, r.PR)
		e.detail = "pull request · " + prStateWord(pr) + " · " + sp.Name + " / " + wt.DisplayName()
		if t, ok := u.state.PRTab(wt.ID); ok && t.Active().PR == r.PR {
			e.label = t.Title
			e.current = onScreen && active.ID == t.ID
		}
		title := strings.TrimPrefix(e.label, fmt.Sprintf("#%d ", r.PR))
		e.open = func() {
			if wt.ID != u.state.ActiveWorktreeID {
				u.sink.Push(core.OpenWorktree{ID: wt.ID})
			}
			u.sink.Push(core.OpenPR{WorktreeID: wt.ID, Number: r.PR, Title: title})
		}
	default:
		e.id = fmt.Sprintf("place:%s:%s:%s:%s", wt.ID, r.Kind, r.Path, r.Service)
		e.detail = recentDetail(r.Kind, sp, wt, false)
		if r.Path != "" {
			e.detail = kindWord(r.Kind) + " · " + r.Path + " · " + sp.Name + " / " + wt.DisplayName()
		}
		e.current = u.state.OnScreen(r)
		e.open = func() {
			if wt.ID != u.state.ActiveWorktreeID {
				u.sink.Push(core.OpenWorktree{ID: wt.ID})
			}
			u.sink.Push(core.OpenRecent{Entry: r})
		}
	}
	return e
}

func kindWord(k core.PaneKind) string {
	if k == core.PanePerf {
		return "performance"
	}
	return string(k)
}

func tabKind(t core.Tab) core.PaneKind {
	p, _ := t.TitlePane()
	if p.AgentID != "" {
		return core.PaneAgent
	}
	return p.Kind
}

func recentDetail(kind core.PaneKind, sp core.Space, wt core.Worktree, closed bool) string {
	d := kindWord(kind) + " · " + sp.Name + " / " + wt.DisplayName()
	if closed {
		d = "closed · " + d
	}
	return d
}

func (u *UI) layoutRecentTabs(gtx layout.Context) {
	p := &u.popup
	if !p.focused {
		p.focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.query})
	}
	n := len(p.entries)
	for {
		ev, ok := p.numberedEvent(gtx, &p.query, []key.Modifiers{0, recentNumberMods},
			key.Filter{Focus: &p.query, Name: key.NameUpArrow},
			key.Filter{Focus: &p.query, Name: key.NameDownArrow},
			key.Filter{Focus: &p.query, Name: key.NamePageUp},
			key.Filter{Focus: &p.query, Name: key.NamePageDown},
			key.Filter{Focus: &p.query, Name: key.NameTab, Optional: key.ModShift},
			key.Filter{Focus: &p.query, Name: key.NameReturn},
			key.Filter{Focus: &p.query, Name: key.NameEscape},
		)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch {
		case p.selectNumber(e, recentNumberMods), p.query.Text() == "" && p.selectNumber(e, 0):
			u.activateRecentTab()
			return
		case e.Name == key.NameEscape:
			u.escape()
			return
		case n == 0:
		case e.Name == key.NameDownArrow, e.Name == key.NameTab && !e.Modifiers.Contain(key.ModShift):
			p.selected = (p.selected + 1) % n
		case e.Name == key.NameUpArrow, e.Name == key.NameTab:
			p.selected = (p.selected - 1 + n) % n
		case e.Name == key.NamePageDown:
			p.selected = min(p.selected+recentVisibleRows, n-1)
		case e.Name == key.NamePageUp:
			p.selected = max(p.selected-recentVisibleRows, 0)
		case e.Name == key.NameReturn:
			u.activateRecentTab()
			return
		}
	}
	for {
		ev, ok := p.query.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.ChangeEvent:
			p.entries = filterRecent(p.recentAll, p.query.Text())
			p.selected, p.scroll = 0, 0
			n = len(p.entries)
		case widget.SubmitEvent:
			u.activateRecentTab()
			return
		}
	}
	for len(p.clicks) < n {
		p.clicks = append(p.clicks, widget.Clickable{})
	}
	for i := range p.entries {
		if p.clicks[i].Clicked(gtx) {
			p.selected = i
			u.activateRecentTab()
			return
		}
	}
	p.scroll = scrollToShow(p.scroll, p.selected, recentVisibleRows, n)

	u.overlay(gtx, layout.N, 120, 640, "popup:recent", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.tag)
		var idx []int
		for i := p.scroll; i < min(p.scroll+recentVisibleRows, n); i++ {
			idx = append(idx, i)
		}
		title, hint, footer := "Recent tabs", recentPlaceholder, p.recentFooter()
		if p.places {
			title, hint, footer = "Recent", placesPlaceholder, "type finds · "+p.recentNumberHint()+" opens · ↑↓ move · ↩ brings it back · Esc closes"
		}
		if n > recentVisibleRows {
			title += fmt.Sprintf(" · tab %d of %d", p.selected+1, n)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Top: 10, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return smallIconColour(gtx, u.icons.search, theme.IconInline, theme.TextDim)
						}),
						hspace(theme.Pad),
						layout.Flexed(1, u.area("field:recent", func(gtx layout.Context) layout.Dimensions {
							return u.editor(&p.query, hint).Layout(gtx)
						})),
					)
				})
			}),
			layout.Rigid(hline(theme.BorderLight)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if n == 0 {
					msg := "no tabs yet"
					switch {
					case p.places && len(p.recentAll) > 0:
						msg = "no place matches"
					case p.places:
						msg = "no places yet"
					case len(p.recentAll) > 0:
						msg = "no tabs match"
					}
					return layout.Inset{Left: 12, Top: 10, Bottom: 10}.Layout(gtx,
						labelled("recent:empty", u.label(theme.FontUI, theme.TextSize, theme.TextDim, msg).Layout))
				}
				return u.popupColumn(gtx, "recent:", title, idx)
			}),
			layout.Rigid(hline(theme.BorderLight)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Top: 6, Bottom: 6}.Layout(gtx,
					u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, footer).Layout)
			}),
		)
	})
}

func scrollToShow(first, selected, rows, n int) int {
	if selected < first {
		first = selected
	}
	if selected >= first+rows {
		first = selected - rows + 1
	}
	return max(0, min(first, n-rows))
}

func (u *UI) activateRecentTab() {
	p := &u.popup
	if p.selected < 0 || p.selected >= len(p.entries) {
		u.closePopup()
		return
	}
	e := p.entries[p.selected]
	u.closePopup()
	u.openRecentEntry(e)
}

func (u *UI) openRecentEntry(e switcherEntry) {
	id := e.id
	switch {
	case e.open != nil && e.ownFocus:
		e.open()
		return
	case e.open != nil:
		e.open()
	case strings.HasPrefix(id, "tab:"):
		tab := core.ID(strings.TrimPrefix(id, "tab:"))
		_, card := u.cardOfTab(tab)
		card = card && u.overviewOpen()
		u.sink.Push(core.SelectTab{ID: tab})
		if card {
			return
		}
	case strings.HasPrefix(id, "closed:"):
		u.sink.Push(core.ReopenTab{ID: core.ID(strings.TrimPrefix(id, "closed:"))})
	}
	u.focusArea = areaPane
}

func (p *popupState) recentFooter() string {
	if p.hasRemoved() {
		return "type filters · " + p.recentNumberHint() + " opens · ↑↓ move · ↩ opens · a removed worktree comes back with its tabs · Esc closes"
	}
	return "type filters · " + p.recentNumberHint() + " opens · ↑↓ move · ↩ opens · a closing tab comes back as it was, a closed one resumes · Esc closes"
}

func (p *popupState) hasRemoved() bool {
	for _, e := range p.recentAll {
		if strings.HasPrefix(e.id, "removed:") {
			return true
		}
	}
	return false
}
