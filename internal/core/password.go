package core

type PanePasswordPrompt struct {
	PaneID ID
	On     bool
}

func (PanePasswordPrompt) isCommand() {}

func (a *applier) applyPassword(cmd Command) error {
	switch c := cmd.(type) {
	case PanePasswordPrompt:
		if p := a.s.pane(c.PaneID); p != nil && p.PasswordPrompt != c.On {
			p.PasswordPrompt = c.On
			a.emit(PaneChanged{c.PaneID})
			if ag, ok := a.s.AgentForPane(c.PaneID); ok && !c.On && len(ag.Outbox) > 0 {
				a.emit(OutboxChanged{ag.ID})
			}
		}
		if !c.On && a.s.SecureInput.TurnedOff && !a.s.anyAtPrompt() {
			a.s.SecureInput.TurnedOff = false
			a.emit(SecureInputChanged{})
		}
		return nil
	}
	return ErrUnknownCommand
}
