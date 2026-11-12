package ui

import (
	"gioui.org/io/event"
	"gioui.org/io/key"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (u *UI) navFilters() []event.Filter {
	if u.focusArea == areaPane {
		return nil
	}
	filters := []event.Filter{
		key.Filter{Focus: &u.rootTag, Name: key.NameUpArrow},
		key.Filter{Focus: &u.rootTag, Name: key.NameDownArrow},
		key.Filter{Focus: &u.rootTag, Name: key.NameLeftArrow},
		key.Filter{Focus: &u.rootTag, Name: key.NameRightArrow},
		key.Filter{Focus: &u.rootTag, Name: key.NameReturn},
	}
	if u.focusArea == areaOverview {
		filters = append(filters,
			key.Filter{Focus: &u.rootTag, Name: key.NameLeftArrow, Required: key.ModShift},
			key.Filter{Focus: &u.rootTag, Name: key.NameRightArrow, Required: key.ModShift},
		)
	}
	if u.focusArea == areaCommit || u.focusArea == areaPulls || u.focusArea == areaSpaces || u.focusArea == areaAgents || u.focusArea == areaOverview {
		filters = append(filters,
			key.Filter{Focus: &u.rootTag, Name: key.NameUpArrow, Required: key.ModShift},
			key.Filter{Focus: &u.rootTag, Name: key.NameDownArrow, Required: key.ModShift},
			key.Filter{Focus: &u.rootTag, Name: "A", Required: key.ModShortcut},
		)
	}
	return filters
}

func (u *UI) navigate(e key.Event) bool {
	if u.focusArea == areaPane || u.modal() != "" {
		return false
	}
	switch u.focusArea {
	case areaCommit:
		return u.navigateCommit(e)
	case areaPulls:
		return u.navigatePulls(e)
	case areaFiles:
		return u.navigateFiles(e)
	case areaCompose:
		return u.navigateCompose(e)
	case areaOverview:
		return u.overview.navigate(u, e)
	}
	if u.focusArea == areaSpaces && u.spacesSelKey(e) {
		return true
	}
	if u.focusArea == areaAgents && u.agentsSelKey(e) {
		return true
	}
	if u.panelInOverview() {
		return u.panelKey(e)
	}
	if e.Modifiers != 0 {
		return false
	}
	switch e.Name {
	case key.NameUpArrow, key.NameDownArrow:
		step := 1
		if e.Name == key.NameUpArrow {
			step = -1
		}
		if u.focusArea == areaSpaces {
			u.moveSpacesSelection(step)
		} else {
			u.moveAgentsSelection(step)
		}
	case key.NameLeftArrow, key.NameRightArrow:
		if u.focusArea != areaSpaces {
			return false
		}
		u.foldSpacesSelection(e.Name == key.NameRightArrow)
	case key.NameReturn:
		if u.focusArea == areaSpaces && u.openTreeFile() {
			return true
		}
		if u.focusArea == areaSpaces && u.overviewOpen() {
			rows := u.spaces.rows(u)
			if i := u.spacesCursor(rows); i >= 0 && rows[i].space != nil {
				u.spacesGo(rows[i].space, rows[i].worktree)
			}
			return true
		}
		u.focusArea = areaPane
		u.focusedTab = ""
	default:
		return false
	}
	return true
}

func (u *UI) spacesCursor(rows []treeRow) int {
	if u.spacesSelFile != "" {
		if i := fileCursor(rows, u.spacesSelFile); i >= 0 {
			return i
		}
	}
	space, worktree := u.spacesAt()
	for i, r := range rows {
		if isHiddenSel(u.spacesSelFile) {
			if r.hidden && hiddenSel(r.space.ID) == u.spacesSelFile {
				return i
			}
			continue
		}
		if u.spacesSelFile != "" {
			if r.scratch != "" && "scratch:"+r.scratch == u.spacesSelFile {
				return i
			}
			continue
		}
		if u.spacesSelWorktree {
			if r.worktree != nil && r.file == nil && r.worktree.ID == worktree {
				return i
			}
			continue
		}
		if r.worktree == nil && r.space != nil && !r.hidden && !r.coming && r.reason == core.WorktreeKept && r.space.ID == space {
			return i
		}
	}
	return -1
}

func (u *UI) moveSpacesSelection(step int) {
	rows := u.spaces.rows(u)
	if len(rows) == 0 {
		return
	}
	i := u.spacesCursor(rows)
	next := min(max(i+step, 0), len(rows)-1)
	if i < 0 {
		next = 0
	}
	skip := func(r treeRow) bool {
		return r.file != nil && (r.file.filter || r.file.foot) || r.worktree != nil && r.worktree.Removing || r.coming || r.reason != core.WorktreeKept
	}
	for next > 0 && next < len(rows)-1 && skip(rows[next]) {
		next += step
	}
	if next == i || skip(rows[next]) {
		return
	}
	u.selectTreeRow(rows[next])
}

func (u *UI) selectTreeRow(r treeRow) {
	if r.hidden {
		u.spacesSelFile = hiddenSel(r.space.ID)
		return
	}
	if r.scratchHead {
		u.spacesSelFile = ""
		return
	}
	if r.scratch != "" {
		u.spacesSelFile = "scratch:" + r.scratch
		return
	}
	if r.file != nil {
		u.spacesSelWorktree = true
		u.spacesSelFile = dirKey(r.worktree.ID, r.file.path)
		if r.worktree.ID != u.state.ActiveWorktreeID && !u.overviewOpen() {
			u.sink.Push(core.OpenWorktree{ID: r.worktree.ID})
		}
		return
	}
	u.spacesSelFile = ""
	u.spacesSelWorktree = r.worktree != nil
	u.spacesOpen(r.space, r.worktree)
}

func (u *UI) spacesOpen(sp *core.Space, wt *core.Worktree) {
	switch {
	case u.overviewOpen():
		u.overview.fromSpaces(u, sp, wt)
	case wt != nil:
		u.sink.Push(core.OpenWorktree{ID: wt.ID})
	default:
		u.sink.Push(core.SelectSpace{ID: sp.ID})
	}
}

func (u *UI) openTreeFile() bool {
	rows := u.spaces.rows(u)
	i := u.spacesCursor(rows)
	if i >= 0 && rows[i].scratch != "" {
		if wt, ok := u.state.ActiveWorktree(); ok {
			u.sink.Push(core.OpenFile{WorktreeID: wt.ID, Path: rows[i].scratch, Scratch: true, Pin: true})
			u.focusArea = areaPane
			u.refocus = true
			return true
		}
	}
	if i < 0 {
		return false
	}
	if rows[i].hidden {
		u.toggleHidden(rows[i].space.ID, !rows[i].hiddenOpen)
		return true
	}
	return u.openFileRow(rows[i])
}

func (u *UI) foldSpacesSelection(expand bool) {
	rows := u.spaces.rows(u)
	i := u.spacesCursor(rows)
	if i < 0 {
		return
	}
	r := rows[i]
	switch {
	case r.hidden && expand != r.hiddenOpen:
		u.toggleHidden(r.space.ID, expand)
	case r.hidden && expand:
		u.moveSpacesSelection(1)
	case r.hidden:
		u.selectTreeRow(treeRow{space: r.space})
	case r.file != nil:
		if !u.foldFileRow(r, expand, &u.spacesSelFile) {
			u.selectTreeRow(treeRow{space: r.space, worktree: r.worktree})
		}
	case r.worktree != nil && expand && !u.filesOpen[r.worktree.ID]:
		u.toggleFiles(r.worktree.ID)
	case r.worktree != nil && expand:
		if t, ok := u.fileTreeOf(r.worktree.ID); ok && len(t.children[""]) > 0 {
			u.selectTreeRow(treeRow{space: r.space, worktree: r.worktree, file: &fileRow{path: t.children[""][0].path, dir: t.children[""][0].dir}})
		}
	case r.worktree != nil && !expand && u.filesOpen[r.worktree.ID]:
		u.toggleFiles(r.worktree.ID)
	case r.worktree != nil && !expand:
		u.spacesSelWorktree = false
		u.spacesOpen(r.space, nil)
	case r.worktree == nil && expand && r.space.Collapsed:
		u.sink.Push(core.ToggleSpaceCollapsed{ID: r.space.ID})
	case r.worktree == nil && expand && len(r.space.Worktrees) > 0:
		u.spacesSelWorktree = true
		u.spacesOpen(r.space, &r.space.Worktrees[0])
	case r.worktree == nil && !expand && !r.space.Collapsed:
		u.sink.Push(core.ToggleSpaceCollapsed{ID: r.space.ID})
	}
}

func (u *UI) moveAgentsSelection(step int) {
	rows := u.agents.rows(u)
	var agents []*core.Agent
	for _, r := range rows {
		if r.agent != nil {
			agents = append(agents, r.agent)
		}
	}
	if len(agents) == 0 {
		return
	}
	cur := -1
	tab, ok := u.state.ActiveTab()
	if ok && len(tab.Panes) > 0 {
		for i, ag := range agents {
			if ag.PaneID == tab.Active().ID {
				cur = i
			}
		}
	}
	if cur < 0 && tab.ID != "" {
		if beside, known := u.agents.besideFolded(u, func(a *core.Agent) bool { return a.TabID == tab.ID }, step); known {
			if beside != nil {
				u.sink.Push(core.FocusAgent{ID: beside.ID})
			}
			return
		}
	}
	next := min(max(cur+step, 0), len(agents)-1)
	if cur < 0 {
		next = 0
	}
	if next == cur {
		return
	}
	u.sink.Push(core.FocusAgent{ID: agents[next].ID})
}
