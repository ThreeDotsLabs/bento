package core

const (
	CommitStepStage  = "stage"
	CommitStepCommit = "commit"
)

type SetCommitRun struct {
	WorktreeID ID
	Run        *NoticeProgress
}

type DismissCommitRun struct{ WorktreeID ID }

type CancelCommit struct{ WorktreeID ID }

type OpenCommitOutput struct{ WorktreeID ID }

func (SetCommitRun) isCommand()     {}
func (DismissCommitRun) isCommand() {}
func (CancelCommit) isCommand()     {}
func (OpenCommitOutput) isCommand() {}

type CommitCancelRequested struct{ WorktreeID ID }

type CommitOutputRequested struct {
	WorktreeID ID
	Output     string
}

func (CommitCancelRequested) isEvent() {}
func (CommitOutputRequested) isEvent() {}

func (c Changes) Committing() bool { return c.Run != nil && c.Run.Running }

func (a *applier) applyCommitRun(cmd Command) error {
	var id ID
	switch c := cmd.(type) {
	case SetCommitRun:
		id = c.WorktreeID
	case DismissCommitRun:
		id = c.WorktreeID
	case CancelCommit:
		id = c.WorktreeID
	case OpenCommitOutput:
		id = c.WorktreeID
	}
	_, wt := a.s.worktree(id)
	if wt == nil {
		return NotFoundError{"worktree", id}
	}
	switch c := cmd.(type) {
	case SetCommitRun:
		wt.Changes.Run = c.Run
		a.emit(ChangesChanged{wt.ID})
	case DismissCommitRun:
		if wt.Changes.Committing() {
			return ValidationError{"the commit is still running"}
		}
		wt.Changes.Run = nil
		a.emit(ChangesChanged{wt.ID})
	case CancelCommit:
		if !wt.Changes.Committing() {
			return ValidationError{"no commit is running"}
		}
		a.emit(CommitCancelRequested{wt.ID})
	case OpenCommitOutput:
		if wt.Changes.Run == nil || wt.Changes.Run.Output == "" {
			return ValidationError{"the commit printed nothing"}
		}
		a.emit(CommitOutputRequested{WorktreeID: wt.ID, Output: wt.Changes.Run.Output})
	}
	return nil
}
