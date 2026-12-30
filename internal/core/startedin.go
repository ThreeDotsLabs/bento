package core

type StartPlace struct {
	Type         SandboxType `json:"type,omitempty"`
	RemEnv       bool        `json:"remoteEnvironment,omitempty"`
	Network      NetworkMode `json:"network,omitempty"`
	DockerSocket bool        `json:"dockerSocket,omitempty"`
}

type StartedIn struct {
	StartPlace
	NoAsking bool `json:"noAsking,omitempty"`
}

type SetPaneStartedIn struct {
	PaneID ID
	In     *StartedIn
}

func (SetPaneStartedIn) isCommand() {}

func (p Pane) StartedPlace() (StartPlace, bool) {
	if p.StartedIn == nil {
		return StartPlace{}, false
	}
	return p.StartedIn.StartPlace, true
}

func (a *applier) applyStartedIn(cmd Command) error {
	c, ok := cmd.(SetPaneStartedIn)
	if !ok {
		return ErrUnknownCommand
	}
	p := a.pane(c.PaneID)
	if p == nil {
		return NotFoundError{"pane", c.PaneID}
	}
	p.StartedIn = nil
	if c.In != nil {
		in := *c.In
		p.StartedIn = &in
	}
	if ag := a.s.agentByPane(c.PaneID); ag != nil {
		ag.Effort = ""
	}
	return nil
}
