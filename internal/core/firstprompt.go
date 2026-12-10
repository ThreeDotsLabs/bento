package core

type FirstPrompt struct {
	Text   string        `json:"text"`
	Images []PromptImage `json:"images,omitempty"`
}

type (
	KeepFirstPrompt struct {
		PaneID ID
		Prompt FirstPrompt
	}
	FirstPromptGiven struct{ PaneID ID }
)

func (KeepFirstPrompt) isCommand()  {}
func (FirstPromptGiven) isCommand() {}

func (a *applier) applyFirstPrompt(cmd Command) error {
	switch c := cmd.(type) {
	case KeepFirstPrompt:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return ValidationError{"no tab " + string(c.PaneID) + " to keep its task"}
		}
		kept := c.Prompt
		p.FirstPrompt = &kept
	case FirstPromptGiven:
		if p := a.s.pane(c.PaneID); p != nil {
			p.FirstPrompt = nil
		}
	default:
		return ErrUnknownCommand
	}
	return nil
}
