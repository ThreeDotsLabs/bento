package core

import "time"

const (
	StepWaiting           = "Waiting"
	StepServer            = "bento's server"
	StepContainerStarting = "Container starting"
	StepClaudeStarting    = "Claude Code starting"
	StepOpening           = "Opening the conversation"
	StepFirstScreen       = "First screen"
	StepAttaching         = "Attaching to Bento's daemon"
	StepAttachingServer   = "Attaching to bento's server"
)

type AgentStart struct {
	Began         time.Time
	Resume        bool
	Wake          bool
	Attach        bool
	Held          bool
	Steps         []StartStep
	Running       []RunningLine
	Waits         string
	WaitsFirst    bool
	Down, NextTry time.Time
	Log           string
	SignIn        *StartSignIn
	Try           int
	Retry         string
}

const StartLogMax = 64 << 10

type RunningLine struct {
	Command string
	Since   time.Time
}

func (s AgentStart) Active() bool { return !s.Began.IsZero() }

func (s AgentStart) endedAt(now time.Time) AgentStart {
	out := AgentStart{Began: s.Began, Resume: s.Resume, Wake: s.Wake, Held: s.Held, Steps: make([]StartStep, 0, len(s.Steps))}
	for _, st := range s.Steps {
		switch st.State {
		case StepTodo:
			continue
		case StepNow:
			st.State, st.Took = StepDone, max(now.Sub(st.Began), 0)
		}
		out.Steps = append(out.Steps, st)
	}
	return out
}

func (s AgentStart) Took() time.Duration {
	var end time.Time
	for _, st := range s.Steps {
		if e := st.Began.Add(st.Took); !st.Began.IsZero() && e.After(end) {
			end = e
		}
	}
	if end.IsZero() || s.Began.IsZero() {
		return 0
	}
	return end.Sub(s.Began)
}

func (s AgentStart) Waiting() bool {
	for _, st := range s.Steps {
		if st.Name == StepWaiting {
			return st.State == StepNow
		}
	}
	return false
}

func (s AgentStart) WaitsItsTurn() bool { return s.Held && s.Waiting() }

func (s AgentStart) Now() (StartStep, bool) {
	for _, st := range s.Steps {
		if st.State == StepNow {
			return st, true
		}
	}
	return StartStep{}, false
}

type SetAgentStart struct {
	PaneID ID
	Start  AgentStart
}

type SetStartHold struct {
	PaneID ID
	Facts  HoldFacts
}

type StartNow struct{ PaneID ID }

type AgentStartChanged struct{ PaneID ID }

type StartNowRequested struct{ PaneID ID }

func (SetAgentStart) isCommand() {}
func (SetStartHold) isCommand()  {}
func (StartNow) isCommand()      {}

func (AgentStartChanged) isEvent() {}
func (StartNowRequested) isEvent() {}

func (a *applier) applyAgentStart(cmd Command) error {
	switch c := cmd.(type) {
	case SetAgentStart:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		if p.Starting.Active() && !c.Start.Active() {
			a.keepTryTail(c.PaneID)
			p.LastStart = p.Starting.endedAt(a.now)
			p.Creation = nil
		}
		p.Starting = c.Start
		a.emit(AgentStartChanged{c.PaneID})
		if c.Start.Active() && !c.Start.Waiting() {
			a.startWakes(c.PaneID)
		}
		return nil
	case SetStartHold:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		p.StartHold = c.Facts
		a.emit(AgentStartChanged{c.PaneID})
		return nil
	case StartNow:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		if !p.Starting.Waiting() {
			return ValidationError{"this agent is not waiting for its turn"}
		}
		a.emit(StartNowRequested{c.PaneID})
		return nil
	}
	return ErrUnknownCommand
}
