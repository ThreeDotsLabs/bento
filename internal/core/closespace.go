package core

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type ClosedSpace struct {
	Space          Space
	Index          int
	Agents         []Agent
	Recent         []RecentTab
	Until          time.Time
	Parked         bool
	Active         bool
	ActiveWorktree ID
	Notice         ID
	Removed        []RemovedWorktree
	Final          bool
}

const ClosedSpaceKeptFor = 24 * time.Hour

type UndoCloseSpace struct{ ID ID }

type ExpireClosedSpaces struct{ IDs []ID }

func (UndoCloseSpace) isCommand()     {}
func (ExpireClosedSpaces) isCommand() {}

type SpaceReopened struct{ ID ID }

type SpaceCloseExpired struct{ ID ID }

func (SpaceReopened) isEvent()     {}
func (SpaceCloseExpired) isEvent() {}

func (s *State) SpaceClosed(id ID) bool {
	return slices.ContainsFunc(s.ClosedSpaces, func(c ClosedSpace) bool { return c.Space.ID == id })
}

func (s *State) ClosedSpacesDue(now time.Time) []ID {
	var due []ID
	for _, c := range s.ClosedSpaces {
		if !now.Before(c.Until) && !s.noticeHeld(c.Notice) {
			due = append(due, c.Space.ID)
		}
	}
	return due
}

func (s *State) NextClosedSpace() (time.Time, bool) {
	var t time.Time
	for _, c := range s.ClosedSpaces {
		if s.noticeHeld(c.Notice) {
			continue
		}
		if t.IsZero() || c.Until.Before(t) {
			t = c.Until
		}
	}
	return t, !t.IsZero()
}

func (c ClosedSpace) parkedPanes(out map[ID]bool) {
	if !c.Parked {
		return
	}
	for i := range c.Space.Worktrees {
		wt := &c.Space.Worktrees[i]
		for i := range wt.Tabs {
			t := &wt.Tabs[i]
			if !canPark(*t) {
				continue
			}
			for i := range t.Panes {
				p := &t.Panes[i]
				out[p.ID] = true
			}
		}
	}
}

func (a *applier) applyCloseSpace(cmd Command) error {
	switch c := cmd.(type) {
	case UndoCloseSpace:
		return a.undoCloseSpace(c)
	case ExpireClosedSpaces:
		for _, id := range c.IDs {
			i := slices.IndexFunc(a.s.ClosedSpaces, func(c ClosedSpace) bool { return c.Space.ID == id })
			if i < 0 {
				continue
			}
			closed := &a.s.ClosedSpaces[i]
			if closed.Final {
				a.s.ClosedSpaces = slices.Delete(a.s.ClosedSpaces, i, i+1)
				continue
			}
			a.dropNotice(closed.Notice)
			closed.Final, closed.Parked, closed.Notice = true, false, ""
			closed.Until = a.now.Add(ClosedSpaceKeptFor)
			for j := range closed.Recent {
				closed.Recent[j].ParkedUntil, closed.Recent[j].Agents = time.Time{}, nil
			}
			a.emit(SpaceCloseExpired{ID: id})
		}
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) keepClosedSpace(sp Space, index int) (interrupt []ID) {
	grace := a.closeGrace(false)
	c := ClosedSpace{
		Space: sp, Index: index, Parked: grace > 0,
		Until:  a.now.Add(max(grace, DefaultCloseGrace)),
		Active: a.s.ActiveSpaceID == sp.ID, ActiveWorktree: a.s.ActiveWorktreeID,
	}
	agents, shells, working := 0, 0, 0
	for _, ag := range a.s.Agents {
		if ag.SpaceID == sp.ID {
			c.Agents = append(c.Agents, ag)
		}
	}
	for _, r := range a.s.Removed {
		if r.SpaceID == sp.ID && !keptWithItsFolder(r) {
			c.Removed = append(c.Removed, r)
		}
	}
	for _, e := range a.s.Recent {
		if e.SpaceID == sp.ID {
			c.Recent = append(c.Recent, e)
		}
	}
	for i := range sp.Worktrees {
		wt := &sp.Worktrees[i]
		for i := range wt.Tabs {
			t := &wt.Tabs[i]
			if !canPark(*t) {
				continue
			}
			for i := range t.Panes {
				p := &t.Panes[i]
				switch ag := a.s.agentByPane(p.ID); {
				case ag == nil:
					shells++
				default:
					agents++
					if ag.Status == Working {
						working++
						if c.Parked && a.s.Settings.InterruptWorking {
							interrupt = append(interrupt, p.ID)
						}
					}
				}
			}
		}
	}
	n := Notice{
		Title:   "Closed space " + sp.Name,
		Info:    true,
		SpaceID: sp.ID,
		Until:   c.Until,
		Actions: []NoticeAction{{Label: "Undo", Cmd: UndoCloseSpace{ID: sp.ID}}},
	}
	var parts []string
	if agents > 0 {
		s := fmt.Sprintf("%d %s", agents, plural(agents, "agent"))
		switch {
		case working > 0 && len(interrupt) > 0:
			s += fmt.Sprintf(" (%d interrupted)", len(interrupt))
		case working > 0 && c.Parked:
			s += fmt.Sprintf(" (%d still working)", working)
		}
		parts = append(parts, s)
	}
	if shells > 0 {
		parts = append(parts, fmt.Sprintf("%d %s", shells, plural(shells, "shell")))
	}
	n.Body = "Files on disk are not touched"
	if c.Parked && len(parts) > 0 {
		n.Kind = CloseNoticeKind
		n.Body += " · " + strings.Join(parts, ", ") + " · still running"
		n.Actions = append(n.Actions, NoticeAction{Label: closeNowLabel, Cmd: ExpireClosedSpaces{IDs: []ID{sp.ID}}, Quiet: true})
	} else {
		c.Parked = false
	}
	if went := WaitingWentSays(a.s.WaitingIn(sp.Worktrees...)); went != "" {
		n.Body += " · " + went
	}
	n.ID = a.s.newID("notice")
	c.Notice = n.ID
	a.s.Notices = append(a.s.Notices, n)
	a.emit(NoticesChanged{})
	a.s.ClosedSpaces = append(a.s.ClosedSpaces, c)
	return interrupt
}

func (a *applier) dropNotice(id ID) {
	before := len(a.s.Notices)
	a.s.Notices = slices.DeleteFunc(a.s.Notices, func(n Notice) bool { return n.ID == id })
	if len(a.s.Notices) != before {
		a.emit(NoticesChanged{})
	}
}

func (a *applier) undoCloseSpace(c UndoCloseSpace) error {
	i := slices.IndexFunc(a.s.ClosedSpaces, func(x ClosedSpace) bool { return x.Space.ID == c.ID })
	if i < 0 {
		return ValidationError{"the space can no longer be brought back"}
	}
	closed := a.s.ClosedSpaces[i]
	if _, taken := a.s.SpaceByName(closed.Space.Name); taken {
		return ValidationError{fmt.Sprintf("a space named %q exists again", closed.Space.Name)}
	}
	a.s.ClosedSpaces = slices.Delete(a.s.ClosedSpaces, i, i+1)
	a.dropNotice(closed.Notice)
	if !closed.Parked {
		for i := range closed.Space.Worktrees {
			closed.Space.Worktrees[i].Tabs = endedTerms(closed.Space.Worktrees[i].Tabs)
		}
	}
	a.s.Spaces = slices.Insert(a.s.Spaces, min(closed.Index, len(a.s.Spaces)), closed.Space)
	a.s.Agents = append(a.s.Agents, closed.Agents...)
	a.s.Removed = append(a.s.Removed, closed.Removed...)
	for i := range a.s.Removed {
		if r := &a.s.Removed[i]; r.SpaceID == c.ID {
			r.SpacePath = ""
		}
	}
	a.s.Recent = append(a.s.Recent, closed.Recent...)
	if len(a.s.Recent) > MaxRecentTabs {
		a.s.Recent = a.s.Recent[:MaxRecentTabs]
	}
	a.emit(SpaceReopened{ID: c.ID})
	a.made(spaceChange(closed.Space, SpaceKeyFolder, "", closed.Space.Path))
	if !closed.Active {
		return nil
	}
	sp := a.s.space(c.ID)
	if _, wt := a.s.worktree(closed.ActiveWorktree); wt != nil {
		a.setSelection(sp.ID, wt.ID, wt.ActiveTabID)
		return nil
	}
	a.selectFirstWorktree(sp)
	return nil
}

func keptWithItsFolder(r RemovedWorktree) bool { return r.Trash != "" }

func (a *applier) keepKeptRecords(sp Space) {
	other := ID("")
	for i := range a.s.Spaces {
		o := &a.s.Spaces[i]
		if o.ID != sp.ID && o.Path != "" && filepath.Clean(o.Path) == filepath.Clean(sp.Path) {
			other = o.ID
			break
		}
	}
	for i := range a.s.Removed {
		r := &a.s.Removed[i]
		if r.SpaceID != sp.ID || !keptWithItsFolder(*r) {
			continue
		}
		if other != "" {
			r.SpaceID = other
			continue
		}
		r.SpacePath = sp.Path
	}
}

func (a *applier) adoptKeptRecords(sp Space) {
	if sp.Path == "" {
		return
	}
	for i := range a.s.Removed {
		r := &a.s.Removed[i]
		if r.SpacePath == "" || a.s.space(r.SpaceID) != nil || filepath.Clean(r.SpacePath) != filepath.Clean(sp.Path) {
			continue
		}
		r.SpaceID, r.SpacePath = sp.ID, ""
	}
}
