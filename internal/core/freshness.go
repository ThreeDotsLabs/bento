package core

import (
	"fmt"
	"strings"
	"time"
)

const NoRemote = "no remote"

const NothingPushed = "origin has no branch yet"

type BehindMode string

const (
	BehindAbove  BehindMode = ""
	BehindNever  BehindMode = "never"
	BehindAlways BehindMode = "always"
)

type MergedMode string

const (
	MergedDim   MergedMode = ""
	MergedLeave MergedMode = "leave"
	MergedGroup MergedMode = "group"
)

const DefaultBehindAbove = 10

type FreshnessSettings struct {
	Behind            BehindMode    `json:"behind,omitempty"`
	Above             int           `json:"above,omitempty"`
	Merged            MergedMode    `json:"merged,omitempty"`
	FetchOff          bool          `json:"fetchOff,omitempty"`
	AheadOff          bool          `json:"aheadOff,omitempty"`
	HintDone          bool          `json:"hintDone,omitempty"`
	DirtyOff          bool          `json:"dirtyOff,omitempty"`
	DirtyHideWorking  bool          `json:"dirtyHideWorking,omitempty"`
	PRNumbersOff      bool          `json:"prNumbersOff,omitempty"`
	DirtyHintDone     bool          `json:"dirtyHintDone,omitempty"`
	PRSuggest         PRSuggestMode `json:"prSuggest,omitempty"`
	HideMerged        bool          `json:"hideMerged,omitempty"`
	HideNoAgents      bool          `json:"hideNoAgents,omitempty"`
	MergeAgentPrompt  string        `json:"mergeAgentPrompt,omitempty"`
	RebaseAgentPrompt string        `json:"rebaseAgentPrompt,omitempty"`
}

func (f FreshnessSettings) ShowsAhead() bool { return !f.AheadOff }

func (f FreshnessSettings) ShowsPRNumbers() bool { return !f.PRNumbersOff }

func (f FreshnessSettings) ShowsDirty() bool { return !f.DirtyOff }

func (f FreshnessSettings) BehindAbove() int {
	if f.Above <= 0 {
		return DefaultBehindAbove
	}
	return f.Above
}

func (f FreshnessSettings) ShowsBehind(n int) bool {
	if n <= 0 {
		return false
	}
	switch f.Behind {
	case BehindNever:
		return false
	case BehindAlways:
		return true
	}
	return n >= f.BehindAbove()
}

type MergedPR struct {
	Number      int
	Title       string
	MergedAt    time.Time
	By          string
	URL         string
	HeadMatches bool
}

type Freshness struct {
	Known         bool
	Err           string
	NoCommits     bool
	Base          string
	IsBase        bool
	Ref           string
	Ahead         int
	Behind        int
	Contained     bool
	OwnCommits    bool
	PR            *MergedPR
	FetchedAt     time.Time
	FetchErr      string
	FetchLine     string
	Local         string
	OldestMissing time.Time
	Pushed        bool
	PushedHead    string
	PushedAhead   int
	PushedAt      time.Time
	PushedSeen    time.Time
	OwnMerges     bool
	StackWhy      string
	Check         *PullCheck
	Uncommitted   []string
	Open, OpenWhy string
	StackNote     string
	Landing       *Landing
}

type Landing struct {
	Arrive, Lacks int
}

func (f Freshness) Unpushed() int {
	if !f.Pushed {
		return f.Ahead
	}
	return max(f.Ahead-f.PushedAhead, 0)
}

func (f Freshness) UnpushedKnown() bool {
	return f.Pushed || !f.IsBase || f.Ref != f.Base
}

func (f Freshness) UpdateMerges() bool {
	return f.OwnMerges || !f.IsBase && f.Pushed && f.PushedAhead > 0
}

func (f Freshness) UpdateDue() UpdateHow {
	switch {
	case f.Behind == 0:
		return ""
	case f.Ahead == 0 && f.IsBase:
		return UpdatePull
	case f.Ahead == 0:
		return UpdateFastForward
	case f.UpdateMerges():
		return UpdateMerge
	}
	return UpdateRebase
}

type FreshState int

const (
	FreshUnknown FreshState = iota
	FreshCurrent
	FreshNew
	FreshBehind
	FreshMerged
)

func (f Freshness) State() FreshState {
	switch {
	case !f.Known || f.Err != "":
		return FreshUnknown
	case f.IsBase:
	case f.PR != nil && f.PR.HeadMatches:
		return FreshMerged
	case f.PR == nil && f.Contained && f.OwnCommits:
		return FreshMerged
	}
	switch {
	case f.Behind > 0:
		return FreshBehind
	case !f.IsBase && f.Contained && !f.OwnCommits:
		return FreshNew
	}
	return FreshCurrent
}

type UpdateHow string

const (
	UpdateRebase        UpdateHow = "rebase"
	UpdateMerge         UpdateHow = "merge"
	UpdatePull          UpdateHow = "pull"
	UpdateFastForward   UpdateHow = "ff"
	UpdateAuto          UpdateHow = "update"
	UpdatePullBranch    UpdateHow = "pull-branch"
	UpdateMergeIntoBase UpdateHow = "ff-base"
)

const UpdateKind = "update-worktree"

const FetchKind = "fetch-main"

func (s *State) RunningUpdate(wt ID) (Notice, bool) {
	for _, n := range s.Notices {
		if n.Kind == UpdateKind && n.WorktreeID == wt && n.Progress != nil && n.Progress.Running {
			return n, true
		}
	}
	return Notice{}, false
}

type (
	SetFreshnessSettings struct{ Settings FreshnessSettings }
	DismissFreshnessHint struct{}
	FetchMain            struct{ SpaceID ID }
	UseMacMainThere      struct{ WorktreeID ID }
	UpdateFromMain       struct {
		WorktreeID ID
		How        UpdateHow
		Background bool
	}
	MergeWithAgent struct {
		WorktreeID ID
		Rebase     bool
		Ref        string
		To         ID
	}
	AskMergeWithAgent struct {
		WorktreeID ID
		Rebase     bool
		Ref        string
	}
	AskFixConflicts struct {
		WorktreeID ID
		Task       string
	}
	FixConflictsWithAgent struct {
		WorktreeID ID
		Task       string
	}
	AbortUpdate struct {
		WorktreeID     ID
		Op, From, Onto string
	}
	UndoUpdate struct {
		WorktreeID    ID
		Before, After string
	}
)

func (SetFreshnessSettings) isCommand()  {}
func (DismissFreshnessHint) isCommand()  {}
func (FetchMain) isCommand()             {}
func (UseMacMainThere) isCommand()       {}
func (UpdateFromMain) isCommand()        {}
func (MergeWithAgent) isCommand()        {}
func (AskMergeWithAgent) isCommand()     {}
func (AskFixConflicts) isCommand()       {}
func (FixConflictsWithAgent) isCommand() {}
func (AbortUpdate) isCommand()           {}
func (UndoUpdate) isCommand()            {}

type FetchMainRequested struct{ SpaceID ID }

type UseMacMainThereRequested struct{ WorktreeID ID }

func (UseMacMainThereRequested) isEvent() {}

const RemEnvMainLeftKind = "remote-environment-main-left"

type UpdateFromMainRequested struct {
	WorktreeID ID
	How        UpdateHow
	Background bool
}

type MergeWithAgentRequested struct {
	WorktreeID ID
	Rebase     bool
	Ref        string
	To         ID
}

type FixConflictsRequested struct {
	WorktreeID ID
	Task       string
}

type UpdateAbortRequested struct {
	WorktreeID     ID
	Op, From, Onto string
}

type UpdateUndoRequested struct {
	WorktreeID    ID
	Before, After string
}

type FreshnessSettingsChanged struct{}

func (FetchMainRequested) isEvent()       {}
func (UpdateFromMainRequested) isEvent()  {}
func (MergeWithAgentRequested) isEvent()  {}
func (FixConflictsRequested) isEvent()    {}
func (UpdateAbortRequested) isEvent()     {}
func (UpdateUndoRequested) isEvent()      {}
func (FreshnessSettingsChanged) isEvent() {}

func (a *applier) applyFreshness(cmd Command) error {
	f := &a.s.Settings.Freshness
	switch c := cmd.(type) {
	case SetFreshnessSettings:
		n := c.Settings
		switch n.Behind {
		case BehindAbove, BehindNever, BehindAlways:
		default:
			return ValidationError{fmt.Sprintf("unknown behind mode %q", n.Behind)}
		}
		switch n.Merged {
		case MergedDim, MergedLeave:
		default:
			return ValidationError{fmt.Sprintf("unknown merged mode %q", n.Merged)}
		}
		switch n.PRSuggest {
		case PRSuggestBalloon, PRSuggestMark, PRSuggestOff:
		default:
			return ValidationError{fmt.Sprintf("unknown pull request suggestion %q", n.PRSuggest)}
		}
		if n.Above < 0 {
			return ValidationError{"the commit count must not be negative"}
		}
		if n.Above == DefaultBehindAbove {
			n.Above = 0
		}
		n.HintDone, n.DirtyHintDone = f.HintDone, f.DirtyHintDone
		if n.PRSuggest != f.PRSuggest {
			a.ownSwitchMoved(SuggestPR)
		}
		fetchWasOff := f.FetchOff
		*f = n
		a.emit(SettingsChanged{})
		if fetchWasOff != n.FetchOff {
			a.emit(FreshnessSettingsChanged{})
		}
		return nil
	case SetHideMergedWorktrees:
		f.HideMerged = c.On
		a.emit(SettingsChanged{})
		return nil
	case SetHideIdleWorktrees:
		f.HideNoAgents = c.On
		a.emit(SettingsChanged{})
		return nil
	case DismissFreshnessHint:
		f.HintDone = true
		a.emit(SettingsChanged{})
		return nil
	case DismissDirtyHint:
		f.DirtyHintDone = true
		a.emit(SettingsChanged{})
		return nil
	case FetchMain:
		if a.s.space(c.SpaceID) == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		a.emit(FetchMainRequested{SpaceID: c.SpaceID})
		return nil
	case UseMacMainThere:
		if _, wt := a.s.worktree(c.WorktreeID); wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		a.emit(UseMacMainThereRequested{WorktreeID: c.WorktreeID})
		return nil
	case UpdateFromMain:
		if _, wt := a.s.worktree(c.WorktreeID); wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		switch c.How {
		case UpdateRebase, UpdateMerge, UpdatePull, UpdateFastForward, UpdateAuto, UpdatePullBranch, UpdateMergeIntoBase:
		default:
			return ValidationError{fmt.Sprintf("unknown update %q", c.How)}
		}
		a.emit(UpdateFromMainRequested{WorktreeID: c.WorktreeID, How: c.How, Background: c.Background})
		return nil
	case MergeWithAgent:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if wt.Branch == "" || wt.Branch == "HEAD" {
			return ValidationError{"no branch checked out"}
		}
		if ag, ok := a.s.Agent(c.To); c.To != "" && (!ok || ag.WorktreeID != c.WorktreeID) {
			return NotFoundError{"agent", c.To}
		}
		a.emit(MergeWithAgentRequested(c))
		return nil
	case AskMergeWithAgent:
		return ValidationError{"merge with an agent is confirmed in the view"}
	case AskFixConflicts:
		return ValidationError{"fixing conflicts with an agent is confirmed in the view"}
	case FixConflictsWithAgent:
		if _, wt := a.s.worktree(c.WorktreeID); wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if strings.TrimSpace(c.Task) == "" {
			return ValidationError{"the task is empty"}
		}
		a.emit(FixConflictsRequested(c))
		return nil
	case AbortUpdate:
		if _, wt := a.s.worktree(c.WorktreeID); wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		a.emit(UpdateAbortRequested(c))
		return nil
	case UndoUpdate:
		if _, wt := a.s.worktree(c.WorktreeID); wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if _, running := a.s.RunningUpdate(c.WorktreeID); running {
			return ValidationError{"the worktree is being updated"}
		}
		if c.Before == "" || c.After == "" {
			return ValidationError{"the update did not say where the branch was"}
		}
		a.emit(UpdateUndoRequested(c))
		return nil
	}
	return ErrUnknownCommand
}

func RebaseStackNeedsGit(place, version string) string {
	return "Rebase Stack needs git 2.44 on " + place + ": it has " + version
}
