package core

import (
	"slices"
	"time"
)

const RemovedFor = 7 * 24 * time.Hour

type RemovedWorktree struct {
	Worktree Worktree    `json:"worktree"`
	SpaceID  ID          `json:"spaceId"`
	Index    int         `json:"index"`
	Agents   []Agent     `json:"agents,omitempty"`
	Recent   []RecentTab `json:"recent,omitempty"`
	Gone     bool        `json:"gone,omitempty"`
	At       time.Time   `json:"at,omitzero"`
	By       string      `json:"by,omitempty"`
	Lasting  bool        `json:"lasting,omitempty"`
}

type RemoveAsk struct {
	WorktreeID              ID
	Files                   []string
	Commits                 []string
	Base                    string
	Hook                    string
	NoBranch                bool
	Unread                  string
	NoUndo                  bool
	DeleteBranch, BranchSet bool
}

type UndoRemove struct{ ID ID }

type RestoreWorktree struct{ ID ID }

type ForgetRemoved struct{ ID ID }

type KeepRemovedBranch struct{ ID ID }

type AskRemove struct{ Ask RemoveAsk }

type AnswerRemoveAsk struct{}

func (UndoRemove) isCommand()        {}
func (RestoreWorktree) isCommand()   {}
func (ForgetRemoved) isCommand()     {}
func (KeepRemovedBranch) isCommand() {}
func (AskRemove) isCommand()         {}
func (AnswerRemoveAsk) isCommand()   {}

type WorktreeRestoreRequested struct{ ID, SpaceID ID }

type WorktreeRestored struct{ ID ID }

func (WorktreeRestoreRequested) isEvent() {}
func (WorktreeRestored) isEvent()         {}

func (s *State) RemovedWorktree(id ID) (RemovedWorktree, bool) {
	for _, r := range s.Removed {
		if r.Worktree.ID == id && r.Gone {
			return r, true
		}
	}
	return RemovedWorktree{}, false
}

func (a *applier) applyRemoveUndo(cmd Command) error {
	switch c := cmd.(type) {
	case UndoRemove:
		r, ok := a.s.RemovedWorktree(c.ID)
		if !ok || a.s.space(r.SpaceID) == nil {
			return ValidationError{"the worktree can no longer be brought back"}
		}
		a.emit(WorktreeRestoreRequested{ID: c.ID, SpaceID: r.SpaceID})
		return nil
	case RestoreWorktree:
		return a.restoreWorktree(c)
	case ForgetRemoved:
		a.dropRemoved(c.ID)
		return nil
	case KeepRemovedBranch:
		i := slices.IndexFunc(a.s.Removed, func(r RemovedWorktree) bool { return r.Worktree.ID == c.ID && r.Gone })
		if i < 0 {
			return nil
		}
		if b := a.s.Removed[i].Worktree.Branch; b == "" || b == "HEAD" {
			a.dropRemoved(c.ID)
			return nil
		}
		a.s.Removed[i].Lasting = true
		return nil
	case AskRemove:
		if _, wt := a.s.worktree(c.Ask.WorktreeID); wt == nil {
			return NotFoundError{"worktree", c.Ask.WorktreeID}
		}
		ask := c.Ask
		a.s.RemoveAsk = &ask
		return nil
	case AnswerRemoveAsk:
		a.s.RemoveAsk = nil
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) keepRemoved(sp *Space, wt *Worktree, by string) {
	a.dropRemoved(wt.ID)
	r := RemovedWorktree{Worktree: *wt, SpaceID: sp.ID, By: by}
	r.Worktree.Tabs = slices.Clone(wt.Tabs)
	for _, ag := range a.s.Agents {
		if ag.WorktreeID == wt.ID {
			r.Agents = append(r.Agents, ag)
		}
	}
	for _, e := range a.s.Recent {
		if e.WorktreeID == wt.ID {
			r.Recent = append(r.Recent, e)
		}
	}
	a.s.Removed = append(a.s.Removed, r)
}

func (a *applier) settleRemoved(sp *Space, wt *Worktree, keep bool) {
	i := slices.IndexFunc(a.s.Removed, func(r RemovedWorktree) bool { return r.Worktree.ID == wt.ID })
	if i < 0 || !keep {
		a.dropRemoved(wt.ID)
		return
	}
	r := &a.s.Removed[i]
	tabs, active := r.Worktree.Tabs, r.Worktree.ActiveTabID
	r.Worktree = *wt
	r.Worktree.Tabs, r.Worktree.ActiveTabID = tabs, active
	r.Index = slices.IndexFunc(sp.Worktrees, func(w Worktree) bool { return w.ID == wt.ID })
	r.Gone, r.At = true, a.now
	r.Worktree.RemoveOnMerge = nil
}

func (a *applier) giveBackTabs(sp *Space, wt *Worktree) {
	i := slices.IndexFunc(a.s.Removed, func(r RemovedWorktree) bool { return r.Worktree.ID == wt.ID })
	if i < 0 {
		return
	}
	r := a.s.Removed[i]
	a.dropRemoved(wt.ID)
	if len(wt.Tabs) > 0 || len(r.Worktree.Tabs) == 0 {
		return
	}
	wt.Tabs, wt.ActiveTabID = r.Worktree.Tabs, r.Worktree.ActiveTabID
	a.returnAgents(r.Agents)
	a.returnRecent(r.Recent)
	a.emit(WorktreeRestored{ID: wt.ID})
}

func (a *applier) returnAgents(agents []Agent) {
	for _, ag := range agents {
		if ag.Status == Working || ag.Status == Blocked {
			ag.Status = Interrupted
			if a.s.Settings.AfterRestart == AfterRestartIdle {
				ag.Status = Idle
			}
		}
		ag.Resuming = false
		a.s.Agents = append(a.s.Agents, ag)
	}
}

func (a *applier) returnRecent(entries []RecentTab) {
	a.s.Recent = append(a.s.Recent, entries...)
	if len(a.s.Recent) > MaxRecentTabs {
		a.s.Recent = a.s.Recent[:MaxRecentTabs]
	}
}

func (a *applier) dropRemoved(id ID) {
	a.s.Removed = slices.DeleteFunc(a.s.Removed, func(r RemovedWorktree) bool { return r.Worktree.ID == id })
}

func (a *applier) restoreWorktree(c RestoreWorktree) error {
	r, ok := a.s.RemovedWorktree(c.ID)
	if !ok {
		return ValidationError{"the worktree can no longer be brought back"}
	}
	sp := a.s.space(r.SpaceID)
	if sp == nil {
		return NotFoundError{"space", r.SpaceID}
	}
	for _, w := range sp.Worktrees {
		if w.Path == r.Worktree.Path || w.ID == c.ID {
			return ValidationError{"a worktree is at its place again"}
		}
	}
	if r.Lasting {
		for _, w := range sp.Worktrees {
			if w.Branch == r.Worktree.Branch {
				return ValidationError{"its branch " + w.Branch + " is checked out in " + w.DisplayName()}
			}
		}
	}
	a.dropRemoved(c.ID)
	wt := r.Worktree
	wt.Removing = false
	at := min(max(r.Index, 1), len(sp.Worktrees))
	sp.Worktrees = slices.Insert(sp.Worktrees, at, wt)
	a.returnAgents(r.Agents)
	a.returnRecent(r.Recent)
	a.emit(WorktreeCreated{wt.ID})
	a.emit(WorktreeRestored{ID: wt.ID})
	a.setSelection(sp.ID, wt.ID, wt.ActiveTabID)
	return nil
}

func (s *State) ExpiredRemovals(now time.Time) []ID {
	var out []ID
	for _, r := range s.Removed {
		if r.Lasting && !now.Before(r.At.Add(RemovedFor)) {
			out = append(out, r.Worktree.ID)
		}
	}
	return out
}

func (s *State) Recoverable() []RemovedWorktree {
	var out []RemovedWorktree
	for _, r := range s.Removed {
		if r.Gone && s.space(r.SpaceID) != nil {
			out = append(out, r)
		}
	}
	slices.SortStableFunc(out, func(a, b RemovedWorktree) int { return b.At.Compare(a.At) })
	return out
}

func (s *State) RemovedOnBranch(space ID, branch string) []ID {
	var out []ID
	for _, r := range s.Removed {
		if r.SpaceID == space && r.Worktree.Branch == branch {
			out = append(out, r.Worktree.ID)
		}
	}
	return out
}

func (r RemovedWorktree) Title() string {
	for _, t := range r.Worktree.Tabs {
		if t.ID == r.Worktree.ActiveTabID && t.Title != "" {
			return t.Title
		}
	}
	for _, t := range r.Worktree.Tabs {
		if t.Title != "" {
			return t.Title
		}
	}
	return r.Worktree.DisplayName()
}
