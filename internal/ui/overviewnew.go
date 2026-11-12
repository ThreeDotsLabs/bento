package ui

import (
	"slices"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) openOverviewNewTab() {
	u.lookForAgents()
	u.openPopup(popupState{kind: popupOverviewNew})
	p := &u.popup
	p.query.SingleLine, p.query.Submit = true, true
	p.entries = u.overviewNewEntries("")
}

func (u *UI) backToOverviewNew() bool {
	p := &u.popup
	if p.kind != popupNewTab || p.at == nil || !p.at.card {
		return false
	}
	q, origin := p.backQuery, p.origin
	u.popup = popupState{kind: popupOverviewNew, origin: origin}
	p.query.SingleLine, p.query.Submit = true, true
	p.query.SetText(q)
	p.query.SetCaret(len(q), len(q))
	p.entries = u.overviewNewEntries(q)
	return true
}

func (u *UI) ovNewFirst() (sp core.Space, wt core.Worktree, why string) {
	if id := u.state.InFront(); id != "" {
		if s, w, _, ok := u.state.Pane(id); ok {
			return s, w, "the card in front"
		}
	}
	sp, _ = u.state.Space(u.state.ActiveSpaceID)
	wt, _ = u.state.ActiveWorktree()
	return sp, wt, "where you were"
}

func (u *UI) overviewNewEntries(query string) []switcherEntry {
	var out []switcherEntry
	if e, ok := linkEntry(query); ok {
		out = append(out, e)
		query = ""
	}
	first, firstWT, why := u.ovNewFirst()
	row := func(sp *core.Space, wt *core.Worktree, detail string, m agentMarks) switcherEntry {
		e := switcherEntry{id: "where:" + string(wt.ID), label: sp.Name + " / " + wt.DisplayName(), detail: detail}
		e.labelMarks = append(e.labelMarks, m.space...)
		for _, at := range m.branch {
			e.labelMarks = append(e.labelMarks, len(sp.Name)+3+at)
		}
		return e
	}
	order := make([]int, 0, len(u.state.Spaces))
	for i := range u.state.Spaces {
		if u.state.Spaces[i].ID == first.ID {
			order = append([]int{i}, order...)
		} else {
			order = append(order, i)
		}
	}
	if strings.TrimSpace(query) == "" {
		for _, i := range order {
			sp := &u.state.Spaces[i]
			wt, detail := u.ovNewWorktree(sp), ""
			if sp.ID == first.ID && firstWT.ID != "" {
				wt, detail = &firstWT, why
			}
			if wt != nil {
				out = append(out, row(sp, wt, detail, agentMarks{}))
			}
		}
		return out
	}
	var m agentMatcher
	m.sync(query)
	for _, i := range order {
		sp := &u.state.Spaces[i]
		for j := range sp.Worktrees {
			wt := &sp.Worktrees[j]
			if marks, ok := m.match(sp.Name, wt.DisplayName(), ""); ok {
				out = append(out, row(sp, wt, "", marks))
			}
		}
	}
	return out
}

func (u *UI) ovNewWorktree(sp *core.Space) *core.Worktree {
	for j := range sp.Worktrees {
		if sp.ID == u.state.ActiveSpaceID && sp.Worktrees[j].ID == u.state.ActiveWorktreeID {
			return &sp.Worktrees[j]
		}
	}
	if len(sp.Worktrees) == 0 {
		return nil
	}
	return &sp.Worktrees[0]
}

func (u *UI) activateOverviewNew() {
	p := &u.popup
	if p.selected < 0 || p.selected >= len(p.entries) {
		return
	}
	id := p.entries[p.selected].id
	if link, ok := strings.CutPrefix(id, "link:"); ok {
		u.closePopup()
		u.startWorkFrom(link)
		return
	}
	wtID := core.ID(strings.TrimPrefix(id, "where:"))
	for i := range u.state.Spaces {
		sp := &u.state.Spaces[i]
		for j := range sp.Worktrees {
			if wt := &sp.Worktrees[j]; wt.ID == wtID {
				at := newTabPlace{sp: *sp, wt: *wt, card: true}
				q, origin := p.query.Text(), p.origin
				u.popup = popupState{kind: popupNewTab, origin: origin, at: &at, backQuery: q}
				u.popup.entries = u.newTabEntriesAt(at)
				return
			}
		}
	}
}

func (u *UI) layoutOverviewNew(gtx layout.Context) {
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
			u.activateOverviewNew()
			return
		case e.Name == key.NameEscape:
			u.escape()
			return
		case n == 0:
		case e.Name == key.NameDownArrow, e.Name == key.NameTab && !e.Modifiers.Contain(key.ModShift):
			p.selected = (p.selected + 1) % n
		case e.Name == key.NameUpArrow, e.Name == key.NameTab:
			p.selected = (p.selected - 1 + n) % n
		case e.Name == key.NameReturn:
			u.activateOverviewNew()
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
			p.entries = u.overviewNewEntries(p.query.Text())
			p.selected, p.scroll = 0, 0
			n = len(p.entries)
		case widget.SubmitEvent:
			u.activateOverviewNew()
			return
		}
	}
	for len(p.clicks) < n {
		p.clicks = append(p.clicks, widget.Clickable{})
	}
	for i := range p.entries {
		if p.clicks[i].Clicked(gtx) {
			p.selected = i
			u.activateOverviewNew()
			return
		}
	}
	p.scroll = scrollToShow(p.scroll, p.selected, recentVisibleRows, n)
	u.overlay(gtx, layout.N, 120, 560, "popup:ovnew", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.tag)
		var idx []int
		for i := p.scroll; i < min(p.scroll+recentVisibleRows, n); i++ {
			idx = append(idx, i)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Top: 10, Bottom: 6}.Layout(gtx, u.area("field:ovnew", func(gtx layout.Context) layout.Dimensions {
					return u.editor(&p.query, "New tab in… (type a space, a worktree, or paste an issue link)").Layout(gtx)
				}))
			}),
			layout.Rigid(hline(theme.BorderLight)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if n == 0 {
					return layout.Inset{Left: 12, Top: 10, Bottom: 10}.Layout(gtx,
						labelled("ovnew:empty", u.label(theme.FontUI, theme.TextSize, theme.TextDim, "no worktree matches").Layout))
				}
				return u.popupColumn(gtx, "ovnew:", "New tab in…", idx)
			}),
			layout.Rigid(hline(theme.BorderLight)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Top: 6, Bottom: 6}.Layout(gtx,
					u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "type finds a worktree · "+p.recentNumberHint()+" picks · ↑↓ move · ↩ picks · Esc closes").Layout)
			}),
		)
	})
}

const (
	ovExpectFor         = 10 * time.Second
	ovExpectWorktreeFor = 2 * time.Minute
)

type ovExpect struct {
	worktree core.ID
	had      []core.ID
	until    time.Time
	space    core.ID
	branch   string
	from     core.ID
}

func (v *overviewView) expectWorktree(u *UI, space core.ID, branch string) {
	e := &v.expect
	e.worktree, e.had, e.until = "", e.had[:0], u.now.Add(ovExpectWorktreeFor)
	e.space, e.branch, e.from = space, branch, u.state.InFront()
}

func (v *overviewView) expectTab(u *UI, id core.ID) {
	e := &v.expect
	e.worktree, e.had, e.until = id, e.had[:0], u.now.Add(ovExpectFor)
	e.space, e.branch = "", ""
	if wt, ok := u.state.Worktree(id); ok {
		for _, tab := range wt.Tabs {
			for _, p := range tab.Panes {
				e.had = append(e.had, p.ID)
			}
		}
	}
}

func (v *overviewView) expectCard(u *UI) {
	e := &v.expect
	if e.worktree == "" && e.branch == "" {
		return
	}
	if u.now.After(e.until) {
		e.worktree, e.space, e.branch = "", "", ""
		return
	}
	if e.worktree == "" {
		sp, ok := u.state.Space(e.space)
		if !ok || u.state.InFront() != e.from {
			e.space, e.branch = "", ""
			return
		}
		for _, wt := range sp.Worktrees {
			if wt.Branch == e.branch {
				e.worktree, e.space, e.branch = wt.ID, "", ""
			}
		}
		if e.worktree == "" {
			return
		}
	}
	wt, ok := u.state.Worktree(e.worktree)
	if !ok {
		return
	}
	for _, tab := range wt.Tabs {
		for _, p := range tab.Panes {
			if slices.Contains(e.had, p.ID) || p.Kind != core.PaneAgent && p.Kind != core.PaneShell {
				continue
			}
			e.worktree = ""
			v.open(u, p.ID)
			return
		}
	}
}
