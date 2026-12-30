package core

import (
	"slices"
	"strings"
	"time"
)

const (
	RemovingAlready   = "the worktree is already being removed"
	GoneRemoval       = goneWhy + "; close its tabs instead"
	MainCheckoutStays = "the main checkout cannot be removed; close the space instead"
)

const RemoveKind = "remove-worktree"

const (
	RemoveDeleteQuiet = 5 * time.Second
	RemoveHookQuiet   = PushHookQuiet
)

const (
	RemoveStepCheck  = "check"
	RemoveStepClose  = "close"
	RemoveStepHook   = "pre-remove"
	RemoveStepRemove = "remove"
)

type RemoveWorktrees struct {
	IDs                   []ID
	DeleteBranch, NoHooks bool
	Undoable              bool
	FromBentoOnly         bool
	By                    string
}

type CloseRemovedTabs struct {
	ID   ID
	Keep bool
	By   string
}

type FinishRemoval struct {
	ID      ID
	Removed bool
	Keep    bool
	Partly  string
}

type CancelRemoval struct{ SpaceID ID }

type RemoveInTerminal struct {
	ID           ID
	DeleteBranch bool
	HandOver     bool
	NoHooks      bool
}

type DeleteBranch struct {
	SpaceID    ID
	Branch     string
	Repo       string
	WorktreeID ID
	RemEnv     ID
	From       DeleteFrom
}

type DeleteFrom string

const (
	FromButton  DeleteFrom = "button"
	FromBalloon DeleteFrom = "balloon"
)

type ShowChanges struct{ WorktreeID ID }

type SetRemoveSettings struct{ Foreground bool }

func (RemoveWorktrees) isCommand()   {}
func (CloseRemovedTabs) isCommand()  {}
func (FinishRemoval) isCommand()     {}
func (CancelRemoval) isCommand()     {}
func (RemoveInTerminal) isCommand()  {}
func (DeleteBranch) isCommand()      {}
func (ShowChanges) isCommand()       {}
func (SetRemoveSettings) isCommand() {}

type WorktreeRemoveRequested struct {
	ID, SpaceID                  ID
	Force, DeleteBranch, NoHooks bool
	Undoable, Merged, Confirmed  bool
	By                           string
	Copies                       ID
	OrClose                      ID
	Quiet                        bool
	Answered                     ID
	Shown                        *RemoveAsk
	Unlocks                      bool
}

type WorktreeTabsClosed struct {
	ID       ID
	AgentIDs []ID
}

type RemovalCancelRequested struct{ SpaceID ID }

type RemoveInTerminalRequested struct {
	ID           ID
	DeleteBranch bool
	NoHooks      bool
}

type BranchDeleteRequested struct {
	SpaceID    ID
	Branch     string
	Repo       string
	WorktreeID ID
	RemEnv     ID
	From       DeleteFrom
}

func (WorktreeRemoveRequested) isEvent()   {}
func (WorktreeTabsClosed) isEvent()        {}
func (RemovalCancelRequested) isEvent()    {}
func (RemoveInTerminalRequested) isEvent() {}
func (BranchDeleteRequested) isEvent()     {}

func (s *State) RunningRemoval(space ID) (Notice, bool) {
	for _, n := range s.Notices {
		if n.Kind == RemoveKind && n.SpaceID == space && n.Progress != nil && n.Progress.Running {
			return n, true
		}
	}
	return Notice{}, false
}

func (s *State) Removals() []Notice {
	var out []Notice
	for _, n := range s.Notices {
		if n.Kind == RemoveKind && n.Progress != nil && n.Progress.Running {
			out = append(out, n)
		}
	}
	return out
}

func (a *applier) applyRemove(cmd Command) error {
	switch c := cmd.(type) {
	case RemoveWorktree:
		return a.removeWorktree(c)
	case RemoveWorktrees:
		started := false
		for _, id := range c.IDs {
			err := a.removeWorktree(RemoveWorktree{ID: id, DeleteBranch: c.DeleteBranch, NoHooks: c.NoHooks, KeepDefaults: true, Undoable: c.Undoable, FromBentoOnly: c.FromBentoOnly, By: c.By})
			started = started || err == nil
		}
		if !started {
			return ValidationError{"none of the worktrees can be removed"}
		}
		return nil
	case CloseRemovedTabs:
		return a.closeRemovedTabs(c)
	case FinishRemoval:
		return a.finishRemoval(c)
	case CancelRemoval:
		if _, ok := a.s.RunningRemoval(c.SpaceID); !ok {
			return ValidationError{"no removal is running"}
		}
		a.emit(RemovalCancelRequested{c.SpaceID})
		return nil
	case RemoveInTerminal:
		sp, wt := a.s.worktree(c.ID)
		if wt == nil {
			return NotFoundError{"worktree", c.ID}
		}
		if sp.Worktrees[0].ID == c.ID {
			return ValidationError{"the main checkout cannot be removed"}
		}
		if err := a.s.moveHoldsRefused(c.ID); err != nil {
			return err
		}
		if wt.Removing && !c.HandOver {
			return ValidationError{"a removal of " + wt.DisplayName() + " is running: wait for its balloon"}
		}
		wt.Removing = true
		a.emit(RemoveInTerminalRequested{ID: c.ID, DeleteBranch: c.DeleteBranch, NoHooks: c.NoHooks})
		return nil
	case DeleteBranch:
		if a.s.space(c.SpaceID) == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		if c.Branch == "" {
			return ValidationError{"no branch to delete"}
		}
		a.emit(BranchDeleteRequested{SpaceID: c.SpaceID, Branch: c.Branch, Repo: c.Repo, WorktreeID: c.WorktreeID, RemEnv: c.RemEnv, From: c.From})
		return nil
	case ShowChanges:
		return ValidationError{"show changes is run by the view"}
	case CopyText, ShowCrashLog:
		return ValidationError{"copy and show are run by the view"}
	case SetRemoveSettings:
		a.s.Settings.RemoveForeground = c.Foreground
		a.emit(SettingsChanged{})
		return nil
	}
	return a.applyRemoveUndo(cmd)
}

func (a *applier) removeWorktree(c RemoveWorktree) error {
	sp, wt := a.s.worktree(c.ID)
	if wt == nil {
		return NotFoundError{"worktree", c.ID}
	}
	if wt.Removing {
		return ValidationError{RemovingAlready}
	}
	if wt.Gone {
		return ValidationError{GoneRemoval}
	}
	if err := a.s.moveHoldsRefused(c.ID); err != nil {
		return err
	}
	if sp.Worktrees[0].ID == c.ID && len(sp.Worktrees) > 1 {
		return ValidationError{MainCheckoutStays}
	}
	staying := 0
	for i := range sp.Worktrees {
		w := &sp.Worktrees[i]
		if w.ID != c.ID && !w.Removing {
			staying++
		}
	}
	if staying == 0 {
		return ValidationError{"cannot remove the last worktree of a space; close the space instead"}
	}
	if c.FromBentoOnly {
		return a.removeFromBento(sp, wt, strings.TrimSpace(c.By))
	}
	if a.s.RemEnvGone(*wt) {
		return ValidationError{a.s.RemEnvLeftName(*wt) + " is no longer in Bento, so nothing can reach " + wt.DisplayName() + ": Remove From Bento takes it out of the list"}
	}
	if c.Force {
		shown, ok := a.s.removeAsked[c.Answered]
		if c.Answered == "" || !ok || shown.WorktreeID != c.ID || !a.s.removeAskShown[c.Answered] {
			return ValidationError{"a removal that loses work goes only as the answer to its question"}
		}
		a.endRemoveAsk(c.Answered)
		c.shown = &shown
	}
	wt.Removing = true
	wt.RemoveOnMerge = nil
	a.emit(WorktreeRemoveRequested{ID: c.ID, SpaceID: sp.ID, Force: c.Force, DeleteBranch: c.DeleteBranch, NoHooks: c.NoHooks, Undoable: c.Undoable && !c.Force, Merged: c.Merged, Confirmed: c.Confirmed, By: strings.TrimSpace(c.By), Copies: c.Copies, OrClose: c.OrClose, Quiet: c.Quiet, Answered: c.Answered, Shown: c.shown, Unlocks: c.Unlocks})
	var opts RemoveWorktreeOptions
	if c.Remember {
		opts = RemoveWorktreeOptions{DeleteBranch: c.DeleteBranch, Remember: true}
	}
	if !c.KeepDefaults && opts != a.s.Settings.RemoveWorktree {
		a.s.Settings.RemoveWorktree = opts
		a.emit(SettingsChanged{})
	}
	return nil
}

func (a *applier) closeRemovedTabs(c CloseRemovedTabs) error {
	sp, wt := a.s.worktree(c.ID)
	if wt == nil {
		return NotFoundError{"worktree", c.ID}
	}
	if !wt.Removing {
		return ValidationError{"the worktree is not being removed"}
	}
	a.keepRemoved(sp, wt, c.By)
	for i := range wt.Tabs {
		t := &wt.Tabs[i]
		for i := range t.Panes {
			p := &t.Panes[i]
			a.withdraw(p.ID, "its worktree was removed", a.now, false)
		}
	}
	agents := a.forgetWorktree(c.ID)
	wt.Tabs, wt.ActiveTabID = nil, ""
	a.emit(WorktreeTabsClosed{ID: c.ID, AgentIDs: agents})
	if a.s.ActiveWorktreeID == c.ID {
		next := neighbour(sp, c.ID)
		a.landSelection(sp.ID, next.ID, next.ActiveTabID)
	}
	return nil
}

func (a *applier) forgetWorktree(id ID) []ID {
	agents := a.removeAgents(func(ag Agent) bool { return ag.WorktreeID == id })
	a.forgetInBalloons(a.s.parkedIn(func(r RecentTab) bool { return r.WorktreeID == id }))
	a.forgetRecent(func(r RecentTab) bool { return r.WorktreeID == id })
	a.forgetNav(func(p NavPlace) bool { return p.WorktreeID == id })
	a.forgetShips(id)
	delete(a.s.ShipAsks, id)
	return agents
}

func neighbour(sp *Space, id ID) *Worktree {
	idx := slices.IndexFunc(sp.Worktrees, func(w Worktree) bool { return w.ID == id })
	for i := idx + 1; i < len(sp.Worktrees); i++ {
		if !sp.Worktrees[i].Removing {
			return &sp.Worktrees[i]
		}
	}
	for i := idx - 1; i >= 0; i-- {
		if !sp.Worktrees[i].Removing {
			return &sp.Worktrees[i]
		}
	}
	return &sp.Worktrees[0]
}

func (a *applier) finishRemoval(c FinishRemoval) error {
	sp, wt := a.s.worktree(c.ID)
	if wt == nil {
		return NotFoundError{"worktree", c.ID}
	}
	if !c.Removed {
		wt.Removing = false
		startLeftFailed(wt)
		if c.Partly != "" {
			wt.PartlyRemoved, wt.Gone = c.Partly, false
		}
		a.giveBackTabs(sp, wt)
		a.emit(SettingsChanged{})
		return nil
	}
	if len(sp.Worktrees) == 1 {
		return ValidationError{"cannot remove the last worktree of a space; close the space instead"}
	}
	removed := *wt
	a.settleRemoved(sp, wt, c.Keep)
	agents := a.forgetWorktree(c.ID)
	next := neighbour(sp, c.ID).ID
	childrenTakeItsPlace(sp, c.ID)
	sp.Worktrees = slices.DeleteFunc(sp.Worktrees, func(w Worktree) bool { return w.ID == c.ID })
	a.emit(WorktreeRemoved{ID: c.ID, SpaceID: sp.ID, Branch: removed.Branch, Path: removed.Path, AgentIDs: agents})
	if a.s.ActiveWorktreeID == c.ID {
		_, n := a.s.worktree(next)
		a.landSelection(sp.ID, n.ID, n.ActiveTabID)
	}
	return nil
}

func childrenTakeItsPlace(sp *Space, id ID) {
	at := slices.IndexFunc(sp.Worktrees, func(w Worktree) bool { return w.ID == id })
	if at < 0 {
		return
	}
	var children, rest []Worktree
	for i, w := range sp.Worktrees {
		if i > at && w.Parent == id {
			children = append(children, w)
			continue
		}
		rest = append(rest, w)
	}
	if len(children) == 0 {
		return
	}
	sp.Worktrees = slices.Insert(rest, at+1, children...)
}
