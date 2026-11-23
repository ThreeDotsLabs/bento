package core

import (
	"strings"
	"time"
)

type MergeRemoval struct {
	By           string    `json:"by,omitempty"`
	Caller       ID        `json:"caller,omitempty"`
	PR           int       `json:"pr,omitempty"`
	DeleteBranch bool      `json:"deleteBranch,omitempty"`
	At           time.Time `json:"at"`
	PRWords      PRWords   `json:"prWords,omitzero"`
}

type RemoveWhenMerged struct {
	ID           ID
	By           string
	Caller       ID
	PR           int
	DeleteBranch bool
	At           time.Time
	PRWords      PRWords
}

type KeepWorktree struct {
	ID   ID
	User bool
}

func (RemoveWhenMerged) isCommand() {}
func (KeepWorktree) isCommand()     {}

type MergeRemovalChanged struct{ ID ID }

type MergeRemovalKept struct {
	ID     ID
	Caller ID
	Name   string
	PR     int
}

func (MergeRemovalChanged) isEvent() {}
func (MergeRemovalKept) isEvent()    {}

func (a *applier) applyMergeRemoval(cmd Command) error {
	switch c := cmd.(type) {
	case RemoveWhenMerged:
		sp, wt := a.s.worktree(c.ID)
		if wt == nil {
			return NotFoundError{"worktree", c.ID}
		}
		if sp.Worktrees[0].ID == c.ID {
			return ValidationError{"the main checkout cannot be removed"}
		}
		if wt.Removing {
			return ValidationError{"the worktree is being removed already"}
		}
		wt.RemoveOnMerge = &MergeRemoval{By: strings.TrimSpace(c.By), Caller: c.Caller, PR: c.PR, DeleteBranch: c.DeleteBranch, At: c.At, PRWords: c.PRWords}
		a.emit(MergeRemovalChanged{c.ID})
		return nil
	case KeepWorktree:
		_, wt := a.s.worktree(c.ID)
		if wt == nil || wt.RemoveOnMerge == nil {
			return nil
		}
		w := *wt.RemoveOnMerge
		wt.RemoveOnMerge = nil
		a.emit(MergeRemovalChanged{c.ID})
		if c.User && w.Caller != "" {
			a.emit(MergeRemovalKept{ID: c.ID, Caller: w.Caller, Name: wt.DisplayName(), PR: w.PR})
		}
		return nil
	}
	return ErrUnknownCommand
}

func (s *State) MergeRemovals() []Worktree {
	var out []Worktree
	for _, sp := range s.Spaces {
		for _, wt := range sp.Worktrees {
			if wt.RemoveOnMerge != nil && !wt.Removing {
				out = append(out, wt)
			}
		}
	}
	return out
}

func (m MergeRemoval) WaitsFor(pr MergedPR) bool {
	if m.PR != 0 {
		return pr.Number == m.PR
	}
	return !pr.MergedAt.IsZero() && !pr.MergedAt.Before(m.At)
}

func (m MergeRemoval) WaitWords() string {
	if m.PR > 0 {
		return m.PRWords.Ref(m.PR) + " merges"
	}
	return "its " + m.PRWords.PR() + " merges"
}
