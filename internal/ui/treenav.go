package ui

import (
	"gioui.org/io/event"
	"gioui.org/io/key"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

func (u *UI) navFilters() []event.Filter {
	if u.focusArea == uiview.AreaPane {
		return nil
	}
	filters := []event.Filter{
		key.Filter{Focus: &u.rootTag, Name: key.NameUpArrow},
		key.Filter{Focus: &u.rootTag, Name: key.NameDownArrow},
		key.Filter{Focus: &u.rootTag, Name: key.NameLeftArrow},
		key.Filter{Focus: &u.rootTag, Name: key.NameRightArrow},
		key.Filter{Focus: &u.rootTag, Name: key.NameReturn},
	}
	if u.focusArea == uiview.AreaOverview {
		filters = append(filters,
			key.Filter{Focus: &u.rootTag, Name: key.NameLeftArrow, Required: key.ModShift},
			key.Filter{Focus: &u.rootTag, Name: key.NameRightArrow, Required: key.ModShift},
		)
	}
	if u.focusArea == uiview.AreaCommit || u.focusArea == uiview.AreaPulls || u.focusArea == uiview.AreaSpaces || u.focusArea == uiview.AreaAgents || u.focusArea == uiview.AreaOverview {
		filters = append(filters,
			key.Filter{Focus: &u.rootTag, Name: key.NameUpArrow, Required: key.ModShift},
			key.Filter{Focus: &u.rootTag, Name: key.NameDownArrow, Required: key.ModShift},
			key.Filter{Focus: &u.rootTag, Name: "A", Required: keymap.Shortcut()},
		)
	}
	return filters
}

func (u *UI) navigate(e key.Event) bool {
	if u.focusArea == uiview.AreaPane || u.Modal() != "" {
		return false
	}
	switch u.focusArea {
	case uiview.AreaCommit:
		return u.NavigateCommit(e)
	case uiview.AreaPulls:
		return u.NavigatePulls(e)
	case uiview.AreaFiles:
		return u.navigateFiles(e)
	case uiview.AreaCompose:
		return u.navigateCompose(e)
	case uiview.AreaOverview:
		return u.Overview.Navigate(&u.WindowView, e)
	}
	if u.focusArea == uiview.AreaSpaces && u.SpacesSelKey(e) {
		return true
	}
	if u.focusArea == uiview.AreaAgents && u.AgentsSelKey(e) {
		return true
	}
	if u.PanelInOverview() {
		return u.PanelKey(e)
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
		if u.focusArea == uiview.AreaSpaces {
			u.moveSpacesSelection(step)
		} else {
			u.MoveAgentsSelection(step)
		}
	case key.NameLeftArrow, key.NameRightArrow:
		if u.focusArea != uiview.AreaSpaces {
			return false
		}
		u.foldSpacesSelection(e.Name == key.NameRightArrow)
	case key.NameReturn:
		if u.focusArea == uiview.AreaSpaces && u.openTreeFile() {
			return true
		}
		if u.focusArea == uiview.AreaSpaces && u.OverviewOpen() {
			rows := u.Spaces.Rows(&u.WindowView)
			if i := u.spacesCursor(rows); i >= 0 && rows[i].Space != nil {
				u.SpacesGo(rows[i].Space, rows[i].Worktree)
			}
			return true
		}
		u.focusArea = uiview.AreaPane
		u.focusedTab = ""
	default:
		return false
	}
	return true
}

func (u *UI) spacesCursor(rows []uiview.TreeRow) int {
	if u.SpacesSelFile != "" {
		if i := uiview.FileCursor(rows, u.SpacesSelFile); i >= 0 {
			return i
		}
	}
	space, worktree := u.SpacesAt()
	for i, r := range rows {
		if windowview.IsHiddenSel(u.SpacesSelFile) {
			if r.Hidden && windowview.HiddenSel(r.Space.ID) == u.SpacesSelFile {
				return i
			}
			continue
		}
		if u.SpacesSelFile != "" {
			if r.Scratch != "" && "scratch:"+r.Scratch == u.SpacesSelFile {
				return i
			}
			continue
		}
		if u.SpacesSelWorktree {
			if r.Worktree != nil && r.File == nil && r.Worktree.ID == worktree {
				return i
			}
			continue
		}
		if r.Worktree == nil && r.Space != nil && !r.Hidden && !r.Coming && r.Reason == core.WorktreeKept && r.Space.ID == space {
			return i
		}
	}
	return -1
}

func (u *UI) moveSpacesSelection(step int) {
	rows := u.Spaces.Rows(&u.WindowView)
	if len(rows) == 0 {
		return
	}
	i := u.spacesCursor(rows)
	next := min(max(i+step, 0), len(rows)-1)
	if i < 0 {
		next = 0
	}
	skip := func(r uiview.TreeRow) bool {
		return r.File != nil && (r.File.Filter || r.File.Foot) || r.Worktree != nil && r.Worktree.Removing || r.Coming || r.Reason != core.WorktreeKept
	}
	for next > 0 && next < len(rows)-1 && skip(rows[next]) {
		next += step
	}
	if next == i || skip(rows[next]) {
		return
	}
	u.SelectTreeRow(rows[next])
}

func (u *UI) moveSpacesCursorRow(delta int) {
	rows := u.Spaces.Rows(&u.WindowView)
	i := u.spacesCursor(rows)
	if i < 0 {
		return
	}
	r := rows[i]
	switch {
	case r.File != nil || r.Hidden || r.InGroup || r.Coming || r.Scratch != "" || r.ScratchHead || r.Reason != core.WorktreeKept:
	case r.Worktree != nil:
		u.WindowView.MoveWorktree(r.Space, r.Worktree, delta)
	case r.Space != nil:
		u.WindowView.MoveSpace(r.Space, delta)
	}
}

func (u *UI) SelectTreeRow(r uiview.TreeRow) {
	if r.Hidden {
		u.SpacesSelFile = windowview.HiddenSel(r.Space.ID)
		return
	}
	if r.ScratchHead {
		u.SpacesSelFile = ""
		return
	}
	if r.Scratch != "" {
		u.SpacesSelFile = "scratch:" + r.Scratch
		return
	}
	if r.File != nil {
		u.SpacesSelWorktree = true
		u.SpacesSelFile = uiview.DirKey(r.Worktree.ID, r.File.Path)
		if r.Worktree.ID != u.state.ActiveWorktreeID && !u.OverviewOpen() {
			u.sink.Push(core.OpenWorktree{ID: r.Worktree.ID})
		}
		return
	}
	u.SpacesSelFile = ""
	u.SpacesSelWorktree = r.Worktree != nil
	u.spacesOpen(r.Space, r.Worktree)
}

func (u *UI) spacesOpen(sp *core.Space, wt *core.Worktree) {
	switch {
	case u.OverviewOpen():
		u.Overview.FromSpaces(&u.WindowView, sp, wt)
	case wt != nil:
		u.sink.Push(core.OpenWorktree{ID: wt.ID})
	default:
		u.sink.Push(core.SelectSpace{ID: sp.ID})
	}
}

func (u *UI) openTreeFile() bool {
	rows := u.Spaces.Rows(&u.WindowView)
	i := u.spacesCursor(rows)
	if i >= 0 && rows[i].Scratch != "" {
		if wt, ok := u.state.ActiveWorktree(); ok {
			u.sink.Push(core.OpenFile{WorktreeID: wt.ID, Path: rows[i].Scratch, Scratch: true, Pin: true})
			u.focusArea = uiview.AreaPane
			u.refocus = true
			return true
		}
	}
	if i < 0 {
		return false
	}
	if rows[i].Hidden {
		u.ToggleHidden(rows[i].Space.ID, !rows[i].HiddenOpen)
		return true
	}
	return u.OpenFileRow(rows[i])
}

func (u *UI) foldSpacesSelection(expand bool) {
	rows := u.Spaces.Rows(&u.WindowView)
	i := u.spacesCursor(rows)
	if i < 0 {
		return
	}
	r := rows[i]
	switch {
	case r.Hidden && expand != r.HiddenOpen:
		u.ToggleHidden(r.Space.ID, expand)
	case r.Hidden && expand:
		u.moveSpacesSelection(1)
	case r.Hidden:
		u.SelectTreeRow(uiview.TreeRow{Space: r.Space})
	case r.File != nil:
		if !u.FoldFileRow(r, expand, &u.SpacesSelFile) {
			u.SelectTreeRow(uiview.TreeRow{Space: r.Space, Worktree: r.Worktree})
		}
	case r.Worktree != nil && expand && !u.filesOpen[r.Worktree.ID]:
		u.ToggleFiles(r.Worktree.ID)
	case r.Worktree != nil && expand:
		if t, ok := u.FileTreeOf(r.Worktree.ID); ok && len(t.Children[""]) > 0 {
			u.SelectTreeRow(uiview.TreeRow{Space: r.Space, Worktree: r.Worktree, File: &uiview.FileRow{Path: t.Children[""][0].Path, Dir: t.Children[""][0].Dir}})
		}
	case r.Worktree != nil && !expand && u.filesOpen[r.Worktree.ID]:
		u.ToggleFiles(r.Worktree.ID)
	case r.Worktree != nil && !expand:
		u.SpacesSelWorktree = false
		u.spacesOpen(r.Space, nil)
	case r.Worktree == nil && expand && r.Space.Collapsed:
		u.sink.Push(core.ToggleSpaceCollapsed{ID: r.Space.ID})
	case r.Worktree == nil && expand && len(r.Space.Worktrees) > 0:
		u.SpacesSelWorktree = true
		u.spacesOpen(r.Space, &r.Space.Worktrees[0])
	case r.Worktree == nil && !expand && !r.Space.Collapsed:
		u.sink.Push(core.ToggleSpaceCollapsed{ID: r.Space.ID})
	}
}

func (u *UI) MoveAgentsSelection(step int) {
	rows := u.Agents.Rows(&u.WindowView)
	var agents []*core.Agent
	for _, r := range rows {
		if r.Agent != nil {
			agents = append(agents, r.Agent)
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
		if beside, known := u.Agents.BesideFolded(&u.WindowView, func(a *core.Agent) bool { return a.TabID == tab.ID }, step); known {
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
