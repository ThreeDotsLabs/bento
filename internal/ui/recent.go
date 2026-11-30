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

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/search/fuzzy"
	"github.com/ThreeDotsLabs/bento/internal/ui/codeview"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

const recentVisibleRows = 15

func (u *UI) openRecentTabs() {
	entries := u.recentEntries()
	selected := 0
	here := u.activeTabID()
	if u.OverviewOpen() {
		here = u.state.ShownTab()
	}
	if len(entries) > 1 && (entries[0].Current || entries[0].Id == "tab:"+string(here)) {
		selected = 1
	}
	u.CountUse(func(c *reportpb.Usage) { c.NavigationOpened.RecentTabs++ })
	u.openPopup(popupState{recentPopup: recentPopup{recentAll: entries}, PopupList: uiview.PopupList{Kind: uiview.PopupRecent, Entries: entries, Selected: selected}})
	u.popup.Query.SingleLine, u.popup.Query.Submit = true, true
}

const recentPlaceholder = "Type to filter · title, space, worktree, path · Space first for a number"

func (p *popupState) recentNumberHint() string {
	if p.Query.Text() == "" {
		return "1–9"
	}
	return keymap.Chord{Mods: uiview.RecentNumberMods(), Name: "1"}.String() + "–9"
}

func (u *UI) openRecentNumber(e key.Event) bool {
	switch {
	case u.popup.Kind == uiview.PopupRecent && u.popup.selectNumber(e, uiview.RecentNumberMods()):
		u.activateRecentTab()
	case u.popup.Kind == uiview.PopupOverviewNew && u.popup.selectNumber(e, uiview.RecentNumberMods()):
		u.activateOverviewNew()
	default:
		return false
	}
	return true
}

func (p *popupState) clearRecentQuery() bool {
	if p.Kind != uiview.PopupRecent || p.Query.Text() == "" {
		return false
	}
	p.Query.SetText("")
	p.Entries, p.Selected, p.Scroll = p.recentAll, 0, 0
	return true
}

func filterRecent(all []uiview.SwitcherEntry, query string) []uiview.SwitcherEntry {
	var words []*fuzzy.Filter
	for _, w := range strings.Fields(query) {
		words = append(words, fuzzy.NewFilter(w))
	}
	if len(words) == 0 {
		return all
	}
	var named, rest []uiview.SwitcherEntry
entries:
	for _, e := range all {
		e.LabelMarks, e.DetailMarks = nil, nil
		for _, w := range words {
			label, detail := windowview.InOneWord(w, e.Label), windowview.InOneWord(w, e.Detail)
			if len(label)+len(detail) == 0 {
				continue entries
			}
			e.LabelMarks = append(e.LabelMarks, label...)
			e.DetailMarks = append(e.DetailMarks, detail...)
		}
		if len(e.LabelMarks) > 0 {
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

func (u *UI) CardOfTab(id core.ID) (core.ID, bool) {
	_, t, ok := u.TabByID(id)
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

func (u *UI) recentEntries() []uiview.SwitcherEntry {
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
	var entries []uiview.SwitcherEntry
	var ats []time.Time
	listed := map[core.ID]bool{}
	openEntry := func(p place) uiview.SwitcherEntry {
		return uiview.SwitcherEntry{
			Id:      "tab:" + string(p.tab.ID),
			Label:   p.tab.Title,
			Detail:  recentDetail(windowview.TabKind(p.tab), p.sp, p.wt, false),
			Tab:     true,
			Dot:     true,
			Status:  u.state.TabStatus(p.tab.ID),
			NoAgent: windowview.TabKind(p.tab) != core.PaneAgent,
			Shell:   p.tab.ShellMark(u.now),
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
		entries = append(entries, uiview.SwitcherEntry{
			Id:      "closed:" + string(r.TabID),
			Label:   r.Title,
			Detail:  u.recentClosedDetail(r, p.sp, p.wt),
			Tab:     true,
			Dim:     true,
			Dot:     true,
			NoAgent: true,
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

func (u *UI) withRemoved(entries []uiview.SwitcherEntry, ats []time.Time) []uiview.SwitcherEntry {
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

func (u *UI) removedEntry(r core.RemovedWorktree) uiview.SwitcherEntry {
	by := r.By
	if by == "" {
		by = "by you"
	}
	when := uiview.Ago(u.now, r.At)
	if when == "" {
		when = "just now"
	}
	id := r.Worktree.ID
	return uiview.SwitcherEntry{
		Id:      "removed:" + string(id),
		Label:   r.Title(),
		Detail:  codeview.TruncateRunes(r.Worktree.DisplayName(), recentRemovedBranch) + " · removed " + by + ", " + when + " · ↩ brings it back",
		Tab:     true,
		Dim:     true,
		Dot:     true,
		NoAgent: true,
		Open:    func() { u.sink.Push(core.UndoRemove{ID: id}) },
	}
}

func (u *UI) recentViewEntry(r core.RecentTab, sp core.Space, wt core.Worktree) uiview.SwitcherEntry {
	e := uiview.SwitcherEntry{
		Label:   r.Title,
		Tab:     true,
		Dot:     true,
		NoAgent: true,
	}
	active, _ := u.state.ActiveTab()
	onScreen := u.state.ActiveWorktreeID == wt.ID && len(active.Panes) > 0
	switch r.Kind {
	case core.PaneDiff:
		e.Id = fmt.Sprintf("diff:%s:%d:%s", wt.ID, r.PR, r.Path)
		e.Detail = "diff · " + r.Path + " · " + sp.Name + " / " + wt.DisplayName()
		g := u.changesGlyph()
		switch {
		case r.Branch:
			e.Id = fmt.Sprintf("branch-diff:%s:%s", wt.ID, r.Path)
			e.Detail = "branch diff · " + r.Path + " · " + sp.Name + " / " + wt.DisplayName()
			g = u.branchGlyph()
		case r.PR > 0:
			g = u.prGlyph(wt.ID, r.PR)
		}
		e.Glyph = &g
		e.File = r.Path
		shown, shownPR, shownBranch := wt.Changes.Selected, 0, false
		switch {
		case wt.PR.Branch.InDiff && wt.PR.Branch.Open:
			shown, shownBranch = wt.PR.Branch.Selected, true
		case wt.PR.InDiff && wt.PR.Number > 0:
			shown, shownPR = wt.PR.Selected, wt.PR.Number
		}
		e.Current = onScreen && active.Kind() == core.PaneDiff && shown == r.Path && shownPR == r.PR && shownBranch == r.Branch
		e.Open = func() {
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
		e.Id = fmt.Sprintf("editor:%s:%s", wt.ID, r.Path)
		e.File = r.Path
		e.Dot = false
		e.Detail = "editor · " + r.Path + " · " + sp.Name + " / " + wt.DisplayName()
		for _, t := range u.state.EditorTabs(wt.ID) {
			if t.Active().Path == r.Path {
				e.Current = onScreen && active.ID == t.ID
			}
		}
		e.Open = func() {
			if wt.ID != u.state.ActiveWorktreeID {
				u.sink.Push(core.OpenWorktree{ID: wt.ID})
			}
			u.sink.Push(core.OpenFile{WorktreeID: wt.ID, Path: r.Path})
		}
	case core.PanePR:
		e.Id = fmt.Sprintf("pr:%s:%d", wt.ID, r.PR)
		g := u.prGlyph(wt.ID, r.PR)
		e.Glyph = &g
		pr, _ := u.KnownPR(wt.ID, r.PR)
		e.Detail = "pull request · " + shipview.PrStateWord(pr) + " · " + sp.Name + " / " + wt.DisplayName()
		if t, ok := u.state.PRTab(wt.ID); ok && t.Active().PR == r.PR {
			e.Label = t.Title
			e.Current = onScreen && active.ID == t.ID
		}
		title := strings.TrimPrefix(e.Label, fmt.Sprintf("#%d ", r.PR))
		e.Open = func() {
			if wt.ID != u.state.ActiveWorktreeID {
				u.sink.Push(core.OpenWorktree{ID: wt.ID})
			}
			u.sink.Push(core.OpenPR{WorktreeID: wt.ID, Number: r.PR, Title: title})
		}
	default:
		e.Id = fmt.Sprintf("place:%s:%s:%s:%s", wt.ID, r.Kind, r.Path, r.Service)
		e.Detail = recentDetail(r.Kind, sp, wt, false)
		if r.Path != "" {
			e.Detail = kindWord(r.Kind) + " · " + r.Path + " · " + sp.Name + " / " + wt.DisplayName()
		}
		e.Current = u.state.OnScreen(r)
		e.Open = func() {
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
	if k == core.PaneGitHub {
		return "GitHub"
	}
	return string(k)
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
	if !p.Focused {
		p.Focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.Query})
	}
	n := len(p.Entries)
	for {
		ev, ok := p.numberedEvent(gtx, &p.Query, []key.Modifiers{0, uiview.RecentNumberMods()},
			key.Filter{Focus: &p.Query, Name: key.NameUpArrow},
			key.Filter{Focus: &p.Query, Name: key.NameDownArrow},
			key.Filter{Focus: &p.Query, Name: key.NamePageUp},
			key.Filter{Focus: &p.Query, Name: key.NamePageDown},
			key.Filter{Focus: &p.Query, Name: key.NameTab, Optional: key.ModShift},
			key.Filter{Focus: &p.Query, Name: key.NameReturn},
			key.Filter{Focus: &p.Query, Name: key.NameEscape},
		)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch {
		case p.selectNumber(e, uiview.RecentNumberMods()), p.Query.Text() == "" && p.selectNumber(e, 0):
			u.activateRecentTab()
			return
		case e.Name == key.NameEscape:
			u.Escape()
			return
		case n == 0:
		case e.Name == key.NameDownArrow, e.Name == key.NameTab && !e.Modifiers.Contain(key.ModShift):
			p.Selected = (p.Selected + 1) % n
		case e.Name == key.NameUpArrow, e.Name == key.NameTab:
			p.Selected = (p.Selected - 1 + n) % n
		case e.Name == key.NamePageDown:
			p.Selected = min(p.Selected+recentVisibleRows, n-1)
		case e.Name == key.NamePageUp:
			p.Selected = max(p.Selected-recentVisibleRows, 0)
		case e.Name == key.NameReturn:
			u.activateRecentTab()
			return
		}
	}
	for {
		ev, ok := p.Query.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.ChangeEvent:
			p.Entries = filterRecent(p.recentAll, p.Query.Text())
			p.Selected, p.Scroll = 0, 0
			n = len(p.Entries)
		case widget.SubmitEvent:
			u.activateRecentTab()
			return
		}
	}
	for len(p.Clicks) < n {
		p.Clicks = append(p.Clicks, widget.Clickable{})
	}
	for i := range p.Entries {
		if p.Clicks[i].Clicked(gtx) {
			p.Selected = i
			u.activateRecentTab()
			return
		}
	}
	p.Scroll = kit.ScrollToShow(p.Scroll, p.Selected, recentVisibleRows, n)

	u.Overlay(gtx, layout.N, 120, 640, "popup:recent", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.Tag)
		var idx []int
		for i := p.Scroll; i < min(p.Scroll+recentVisibleRows, n); i++ {
			idx = append(idx, i)
		}
		title, hint, footer := "Recent tabs", recentPlaceholder, p.recentFooter()
		if p.places {
			title, hint, footer = "Recent", windowview.PlacesPlaceholder, "type finds · "+p.recentNumberHint()+" opens · ↑↓ move · ↩ brings it back · Esc closes"
		}
		if n > recentVisibleRows {
			title += fmt.Sprintf(" · tab %d of %d", p.Selected+1, n)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Top: 10, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return kit.SmallIconColour(gtx, u.icons.Search, theme.IconInline, theme.TextDim)
						}),
						kit.Hspace(theme.Pad),
						layout.Flexed(1, u.Area("field:recent", func(gtx layout.Context) layout.Dimensions {
							return u.Editor(&p.Query, hint).Layout(gtx)
						})),
					)
				})
			}),
			layout.Rigid(kit.Hline(theme.BorderLight)),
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
						kit.Labelled("recent:empty", u.Label(theme.FontUI, theme.TextSize, theme.TextDim, msg).Layout))
				}
				return u.PopupColumn(gtx, "recent:", title, idx)
			}),
			layout.Rigid(kit.Hline(theme.BorderLight)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Top: 6, Bottom: 6}.Layout(gtx,
					u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, footer).Layout)
			}),
		)
	})
}

func (u *UI) activateRecentTab() {
	p := &u.popup
	if p.Selected < 0 || p.Selected >= len(p.Entries) {
		u.ClosePopup()
		return
	}
	e := p.Entries[p.Selected]
	u.ClosePopup()
	u.openRecentEntry(e)
}

func (u *UI) openRecentEntry(e uiview.SwitcherEntry) {
	id := e.Id
	switch {
	case e.Open != nil && e.OwnFocus:
		e.Open()
		return
	case e.Open != nil:
		e.Open()
	case strings.HasPrefix(id, "tab:"):
		tab := core.ID(strings.TrimPrefix(id, "tab:"))
		_, card := u.CardOfTab(tab)
		card = card && u.OverviewOpen()
		u.sink.Push(core.SelectTab{ID: tab})
		if card {
			return
		}
	case strings.HasPrefix(id, "closed:"):
		u.CountUse(func(c *reportpb.Usage) { c.Tabs.Reopened++ })
		u.sink.Push(core.ReopenTab{ID: core.ID(strings.TrimPrefix(id, "closed:"))})
	}
	u.focusArea = uiview.AreaPane
}

func (p *popupState) recentFooter() string {
	if p.hasRemoved() {
		return "type filters · " + p.recentNumberHint() + " opens · ↑↓ move · ↩ opens · a removed worktree comes back with its tabs · Esc closes"
	}
	return "type filters · " + p.recentNumberHint() + " opens · ↑↓ move · ↩ opens · a closing tab comes back as it was, a closed one resumes · Esc closes"
}

func (p *popupState) hasRemoved() bool {
	for _, e := range p.recentAll {
		if strings.HasPrefix(e.Id, "removed:") {
			return true
		}
	}
	return false
}
