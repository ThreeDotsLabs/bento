package core

import (
	"slices"
	"strings"
)

const MoveKind = "move-changes"

const (
	MoveStepCreate = "create"
	MoveStepCopy   = "copy"
	MoveStepTake   = "take-out"
)

type MoveChanges struct {
	WorktreeID   ID
	Paths        []string
	Branch, Base string
	OpenAgent    bool
	NoHooks      bool
	Into         ID
	FromSource   bool
	Conflicts    bool
	KeepOwn      bool
	Stay         bool
}

const MoveParamAgent = "agent"

type CancelMove struct{ WorktreeID ID }

type MoveBack struct{ NoticeID ID }

type FinishMove struct {
	From, To  ID
	Paths     []string
	Select    bool
	OpenAgent bool
}

func (MoveChanges) isCommand() {}
func (CancelMove) isCommand()  {}
func (MoveBack) isCommand()    {}
func (FinishMove) isCommand()  {}

type MoveRequested struct {
	SpaceID ID
	Move    MoveChanges
}

type MoveCancelRequested struct{ WorktreeID ID }

type MoveBackRequested struct{ NoticeID ID }

func (MoveRequested) isEvent()       {}
func (MoveCancelRequested) isEvent() {}
func (MoveBackRequested) isEvent()   {}

func (s *State) RunningMove(wt ID) (Notice, bool) {
	for _, n := range s.Notices {
		if n.Kind == MoveKind && n.WorktreeID == wt && n.Progress != nil && n.Progress.Running {
			return n, true
		}
	}
	return Notice{}, false
}

func (s *State) Moves() []Notice {
	var out []Notice
	for _, n := range s.Notices {
		if n.Kind == MoveKind && n.Progress != nil && n.Progress.Running {
			out = append(out, n)
		}
	}
	return out
}

func (a *applier) applyMove(cmd Command) error {
	switch c := cmd.(type) {
	case MoveChanges:
		return a.moveChanges(c)
	case CancelMove:
		if _, ok := a.s.RunningMove(c.WorktreeID); !ok {
			return ValidationError{"no move is running"}
		}
		a.emit(MoveCancelRequested{c.WorktreeID})
		return nil
	case MoveBack:
		if c.NoticeID == "" {
			return ValidationError{"no move to undo"}
		}
		a.emit(MoveBackRequested{c.NoticeID})
		return nil
	case FinishMove:
		return a.finishMove(c)
	}
	return ErrUnknownCommand
}

func (a *applier) moveChanges(c MoveChanges) error {
	sp, wt := a.s.worktree(c.WorktreeID)
	if wt == nil {
		return NotFoundError{"worktree", c.WorktreeID}
	}
	if wt.Removing {
		return ValidationError{"the worktree is being removed"}
	}
	if wt.Gone {
		return ValidationError{goneWhy}
	}
	if len(c.Paths) == 0 {
		return ValidationError{"no files to move"}
	}
	if _, ok := a.s.RunningMove(c.WorktreeID); ok {
		return ValidationError{"changes are being moved out of this worktree already"}
	}
	c.Branch, c.Base = strings.TrimSpace(c.Branch), strings.TrimSpace(c.Base)
	if c.Into != "" {
		tsp, target := a.s.worktree(c.Into)
		switch {
		case target == nil:
			return NotFoundError{"worktree", c.Into}
		case tsp.ID != sp.ID || c.Into == c.WorktreeID:
			return ValidationError{"the changes can only move to another worktree of the same space"}
		case target.Removing:
			return ValidationError{"the worktree is being removed"}
		case target.Gone:
			return ValidationError{goneWhy}
		}
		c.Branch = target.Branch
	} else {
		if c.Branch == "" {
			return ValidationError{"branch name must not be empty"}
		}
		for i := range sp.Worktrees {
			w := &sp.Worktrees[i]
			if w.Branch == c.Branch {
				return ValidationError{"worktree for \"" + c.Branch + "\" already exists"}
			}
		}
	}
	c.Paths = slices.Clone(c.Paths)
	a.emit(MoveRequested{SpaceID: sp.ID, Move: c})
	return nil
}

func (a *applier) finishMove(c FinishMove) error {
	_, from := a.s.worktree(c.From)
	if from == nil {
		return NotFoundError{"worktree", c.From}
	}
	sp, to := a.s.worktree(c.To)
	if to == nil {
		return NotFoundError{"worktree", c.To}
	}
	moved := map[string]bool{}
	for _, p := range c.Paths {
		moved[p] = true
	}
	var marks []ReviewMark
	var threads []Thread
	from.Review.Marks = slices.DeleteFunc(from.Review.Marks, func(m ReviewMark) bool {
		if moved[m.Path] {
			marks = append(marks, m)
		}
		return moved[m.Path]
	})
	from.Review.Threads = slices.DeleteFunc(from.Review.Threads, func(t Thread) bool {
		if moved[t.Path] {
			threads = append(threads, t)
		}
		return moved[t.Path]
	})
	if len(marks)+len(threads) > 0 {
		to.Review.Marks = append(slices.DeleteFunc(to.Review.Marks, func(m ReviewMark) bool { return moved[m.Path] }), marks...)
		to.Review.Threads = append(to.Review.Threads, threads...)
		a.emit(ReviewChanged{from.ID})
		a.emit(ReviewChanged{to.ID})
	}
	if to.Removing {
		return nil
	}
	if c.OpenAgent && len(to.Tabs) == 0 {
		a.openTab(a.s.homeOf(to), "", PaneAgent, "", !c.Select)
		return nil
	}
	if !c.Select {
		return nil
	}
	a.setSelection(sp.ID, to.ID, to.ActiveTabID)
	return nil
}
