package core

type StartFromAsk struct {
	ID                     ID
	Move                   MoveChanges
	Dst, Src               string
	Uncommitted, Untracked []string
	Commits                int
	Ignored                int
}

type AskStartFrom struct{ Ask StartFromAsk }

type EndStartFromAsk struct{ ID ID }

func (AskStartFrom) isCommand()    {}
func (EndStartFromAsk) isCommand() {}

func (a *applier) applyStartFromAsk(cmd Command) error {
	switch c := cmd.(type) {
	case AskStartFrom:
		if _, wt := a.s.worktree(c.Ask.Move.Into); wt == nil {
			return NotFoundError{"worktree", c.Ask.Move.Into}
		}
		ask := c.Ask
		if ask.ID == "" {
			ask.ID = a.s.newID("ask")
		}
		a.s.StartFromAsk = &ask
		return nil
	case EndStartFromAsk:
		if a.s.StartFromAsk != nil && a.s.StartFromAsk.ID == c.ID {
			a.s.StartFromAsk = nil
		}
		return nil
	}
	return ErrUnknownCommand
}
