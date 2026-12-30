package core

import (
	"fmt"
	"time"
)

type PRSuggestMode string

const (
	PRSuggestBalloon PRSuggestMode = ""
	PRSuggestMark    PRSuggestMode = "mark"
	PRSuggestOff     PRSuggestMode = "off"
)

func (m PRSuggestMode) Balloon() bool { return m == PRSuggestBalloon }

func (m PRSuggestMode) Mark() bool { return m != PRSuggestOff }

func WantsPR(f Freshness, open bool) bool {
	switch {
	case !f.Known || f.Err != "" || f.IsBase || !f.Pushed || open:
		return false
	case f.PushedAhead <= 0:
		return false
	case f.PR != nil && f.PR.HeadMatches:
		return false
	}
	return true
}

func PRSuggestKey(branch string, f Freshness) string {
	if f.PR != nil {
		return fmt.Sprintf("%s#%d", branch, f.PR.Number)
	}
	return branch
}

type PRWant struct {
	Branch   string
	Base     string
	Ahead    int
	PushedAt time.Time
	By       string
	LastPR   *MergedPR
}

type SetPRSuggestOff struct {
	WorktreeID ID
	Off        bool
}

type MarkPRSuggested struct {
	WorktreeID ID
	Key        string
}

type SawPR struct{ WorktreeID ID }

type ClearPRSuggestOff struct{}

type OpenCreatePR struct {
	WorktreeID ID
}

func (SetPRSuggestOff) isCommand()   {}
func (MarkPRSuggested) isCommand()   {}
func (SawPR) isCommand()             {}
func (ClearPRSuggestOff) isCommand() {}
func (OpenCreatePR) isCommand()      {}

func (a *applier) applyPRSuggest(cmd Command) error {
	switch c := cmd.(type) {
	case SetPRSuggestOff:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		wt.PR.NoSuggest = c.Off
		a.emit(PRChanged{wt.ID})
		return nil
	case MarkPRSuggested:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		wt.PR.Suggested = c.Key
		a.emit(PRChanged{wt.ID})
		return nil
	case SawPR:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if wt.PR.Had != wt.Branch {
			wt.PR.Had = wt.Branch
			a.emit(PRChanged{wt.ID})
		}
		return nil
	case ClearPRSuggestOff:
		for i := range a.s.Spaces {
			for j := range a.s.Spaces[i].Worktrees {
				a.s.Spaces[i].Worktrees[j].PR.NoSuggest = false
			}
		}
		a.emit(SettingsChanged{})
		return nil
	case OpenCreatePR:
		if _, wt := a.s.worktree(c.WorktreeID); wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		return nil
	}
	return ErrUnknownCommand
}
