package windowview

import (
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *WindowView) ovNewFirst() (sp core.Space, wt core.Worktree, why string) {
	if id := u.State().InFront(); id != "" {
		if s, w, _, ok := u.State().Pane(id); ok {
			return s, w, "the card in front"
		}
	}
	sp, _ = u.State().Space(u.State().ActiveSpaceID)
	wt, _ = u.State().ActiveWorktree()
	return sp, wt, "where you were"
}

func (u *WindowView) OverviewNewEntries(query string) []uiview.SwitcherEntry {
	var out []uiview.SwitcherEntry
	if e, ok := LinkEntry(query); ok {
		out = append(out, e)
		query = ""
	}
	if len(u.State().Spaces) == 0 {
		return append(out, NewSpaceEntry)
	}
	first, firstWT, why := u.ovNewFirst()
	row := func(sp *core.Space, wt *core.Worktree, detail string, m agentMarks) uiview.SwitcherEntry {
		e := uiview.SwitcherEntry{Id: "where:" + string(wt.ID), Label: sp.Name + " / " + wt.DisplayName(), Detail: detail}
		e.LabelMarks = append(e.LabelMarks, m.space...)
		for _, at := range m.branch {
			e.LabelMarks = append(e.LabelMarks, len(sp.Name)+3+at)
		}
		return e
	}
	order := make([]int, 0, len(u.State().Spaces))
	for i := range u.State().Spaces {
		if u.State().Spaces[i].ID == first.ID {
			order = append([]int{i}, order...)
		} else {
			order = append(order, i)
		}
	}
	if strings.TrimSpace(query) == "" {
		for _, i := range order {
			sp := &u.State().Spaces[i]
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
		sp := &u.State().Spaces[i]
		for j := range sp.Worktrees {
			wt := &sp.Worktrees[j]
			if marks, ok := m.match(sp.Name, wt.DisplayName(), ""); ok {
				out = append(out, row(sp, wt, "", marks))
			}
		}
	}
	return out
}

var NewSpaceEntry = uiview.SwitcherEntry{Id: "new-space", Label: "New Space…", Detail: "add your project first"}

func (u *WindowView) ovNewWorktree(sp *core.Space) *core.Worktree {
	for j := range sp.Worktrees {
		if sp.ID == u.State().ActiveSpaceID && sp.Worktrees[j].ID == u.State().ActiveWorktreeID {
			return &sp.Worktrees[j]
		}
	}
	if len(sp.Worktrees) == 0 {
		return nil
	}
	return &sp.Worktrees[0]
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

func (v *OverviewView) ExpectWorktree(u *WindowView, space core.ID, branch string) {
	e := &v.expect
	e.worktree, e.had, e.until = "", e.had[:0], u.Now().Add(ovExpectWorktreeFor)
	e.space, e.branch, e.from = space, branch, u.State().InFront()
}

func (v *OverviewView) ExpectTab(u *WindowView, id core.ID) {
	e := &v.expect
	e.worktree, e.had, e.until = id, e.had[:0], u.Now().Add(ovExpectFor)
	e.space, e.branch = "", ""
	if wt, ok := u.State().Worktree(id); ok {
		for _, tab := range wt.Tabs {
			for _, p := range tab.Panes {
				e.had = append(e.had, p.ID)
			}
		}
	}
}

func (v *OverviewView) expectCard(u *WindowView) {
	e := &v.expect
	if e.worktree == "" && e.branch == "" {
		return
	}
	if u.Now().After(e.until) {
		e.worktree, e.space, e.branch = "", "", ""
		return
	}
	if e.worktree == "" {
		sp, ok := u.State().Space(e.space)
		if !ok || u.State().InFront() != e.from {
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
	wt, ok := u.State().Worktree(e.worktree)
	if !ok {
		return
	}
	for _, tab := range wt.Tabs {
		for _, p := range tab.Panes {
			if slices.Contains(e.had, p.ID) || p.Kind != core.PaneAgent && p.Kind != core.PaneShell {
				continue
			}
			e.worktree = ""
			v.Open(u, p.ID)
			return
		}
	}
}
