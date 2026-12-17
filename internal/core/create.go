package core

import "strings"

const CreateKind = "create-worktree"

const (
	CreateStepFetch = "fetch"
	CreateStepCopy  = "copy"
	CreateStepAdd   = "add"
	CreateStepHook  = "on-create"
	CreateStepAgent = "agent"
	CreateStepTask  = "task"
)

type CancelCreate struct {
	SpaceID  ID
	Branch   string
	Reopened bool
}

type CreateInTerminal struct {
	SpaceID      ID
	Branch, Base string
}

type OpenOutputTab struct {
	WorktreeID ID
	Name, Text string
	Terminal   bool
}

func OutputTabTitle(name string) string { return "Output: " + name }

func (CancelCreate) isCommand()     {}
func (CreateInTerminal) isCommand() {}
func (OpenOutputTab) isCommand()    {}

type CreateCancelRequested struct {
	SpaceID  ID
	Branch   string
	Reopened bool
}

type CreateInTerminalRequested struct {
	SpaceID, MainID ID
	Branch, Base    string
}

type OutputTabRequested struct {
	WorktreeID ID
	Name, Text string
	Terminal   bool
}

func (CreateCancelRequested) isEvent()     {}
func (CreateInTerminalRequested) isEvent() {}
func (OutputTabRequested) isEvent()        {}

func (s *State) Creations() []Notice {
	var out []Notice
	for _, n := range s.Notices {
		if n.Creating() {
			out = append(out, n)
		}
	}
	return out
}

func (n Notice) Creating() bool {
	return n.Kind == CreateKind && n.Progress != nil && n.Progress.Running
}

func (s *State) RunningCreate(space ID, branch string) (Notice, bool) {
	for _, n := range s.Notices {
		if n.Creating() && n.SpaceID == space && n.Branch == branch {
			return n, true
		}
	}
	return Notice{}, false
}

func (a *applier) applyCreate(cmd Command) error {
	switch c := cmd.(type) {
	case CancelCreate:
		if _, ok := a.s.RunningCreate(c.SpaceID, c.Branch); !ok {
			return ValidationError{"no such worktree is being created"}
		}
		if f := a.s.CreateFront; f != nil && f.SpaceID == c.SpaceID && f.Branch == c.Branch {
			a.leaveCreate()
		}
		a.emit(CreateCancelRequested(c))
		return nil
	case EditNewWorktree:
		return nil
	case CreateInTerminal:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		branch := strings.TrimSpace(c.Branch)
		if branch == "" {
			return ValidationError{"branch name must not be empty"}
		}
		if len(sp.Worktrees) == 0 {
			return ValidationError{"space has no main worktree"}
		}
		a.emit(CreateInTerminalRequested{SpaceID: sp.ID, MainID: sp.Worktrees[0].ID, Branch: branch, Base: strings.TrimSpace(c.Base)})
		return nil
	case OpenOutputTab:
		if c.WorktreeID == "" {
			c.WorktreeID = a.s.ActiveWorktreeID
			if c.WorktreeID == "" {
				return ValidationError{"no worktree is open to show the output in"}
			}
		}
		if _, wt := a.s.worktree(c.WorktreeID); wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if strings.TrimSpace(c.Text) == "" {
			return ValidationError{"there is no output to show"}
		}
		a.emit(OutputTabRequested(c))
		return nil
	}
	return ErrUnknownCommand
}
