package core

import (
	"regexp"
	"slices"
	"strings"
)

type HoldAgentCommand struct {
	SpaceID ID
	Command string
	Why     string
}

type HoldPaneStart struct {
	PaneID   ID
	Command  string
	From, In string
}

type StartHeldAgent struct {
	PaneID ID
	Answer ScriptAnswer
}

func (a *applier) freeHeld(p *Pane) {
	p.HeldCommand, p.HeldFrom, p.HeldIn = "", "", ""
	if ag := a.s.agentByPane(p.ID); ag != nil {
		ag.StartHeld = false
		a.emit(AgentWaitingChanged{ag.ID})
	}
}

type HeldAgentStartRequested struct {
	PaneID ID
	Once   string
}

func (HoldAgentCommand) isCommand()      {}
func (HoldPaneStart) isCommand()         {}
func (StartHeldAgent) isCommand()        {}
func (HeldAgentStartRequested) isEvent() {}

func (a *applier) applyHeldCommand(cmd Command) error {
	switch c := cmd.(type) {
	case HoldAgentCommand:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		sp.UnseenCommand, sp.UnseenWhy = c.Command, c.Why
		return nil
	case HoldPaneStart:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		p.HeldCommand, p.HeldFrom, p.HeldIn = c.Command, c.From, c.In
		if c.Command == "" {
			p.HeldFrom, p.HeldIn = "", ""
		}
		if ag := a.s.agentByPane(c.PaneID); ag != nil {
			ag.StartHeld = true
			a.emit(AgentWaitingChanged{ag.ID})
		}
		return nil
	case StartHeldAgent:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		if p.HeldCommand == "" {
			return ValidationError{"this tab does not wait for its command"}
		}
		sp := a.s.spaceOfPane(c.PaneID)
		answer := c.Answer
		if answer == "" {
			answer = RunOnce
		}
		sc := Script{Kind: ScriptAgent, Key: "agent.command", Text: p.HeldCommand}
		repo := ""
		if sp != nil {
			repo = sp.Repo()
		}
		switch answer {
		case RunOnce:
		case RunAlways:
			a.allow(repo, sc, a.now)
		case DontRun, DontAskAgain:
			a.refuse(repo, sc, answer == DontAskAgain)
			p.AgentPick = string(AgentClaude)
		default:
			return ValidationError{"unknown answer " + string(answer)}
		}
		if sp != nil && sp.UnseenCommand == p.HeldCommand && (answer == RunAlways || answer == DontAskAgain) {
			sp.UnseenCommand, sp.UnseenWhy = "", ""
		}
		if answer == DontAskAgain && sp != nil && sp.Path != "" {
			a.emit(SpaceConfigSaveRequested{Path: sp.Path, Command: string(AgentClaude), CommandOnly: true, UndoFor: sp.ID})
		}
		once := ""
		if answer == RunOnce {
			once = p.HeldCommand
		}
		held := p.HeldCommand
		a.freeHeld(p)
		a.emit(SandboxSettingsChanged{})
		a.emit(HeldAgentStartRequested{PaneID: c.PaneID, Once: once})
		if sp != nil && (answer == RunAlways || answer == DontAskAgain) {
			eachPane(sp, func(q *Pane) {
				if q.ID == c.PaneID || q.HeldCommand != held {
					return
				}
				if answer == DontAskAgain {
					q.AgentPick = string(AgentClaude)
				}
				a.freeHeld(q)
				a.emit(HeldAgentStartRequested{PaneID: q.ID})
			})
		}
		return nil
	}
	return ErrUnknownCommand
}

func (s *State) spaceOfPane(id ID) *Space {
	for i := range s.Spaces {
		for j := range s.Spaces[i].Worktrees {
			wt := &s.Spaces[i].Worktrees[j]
			for j := range wt.Tabs {
				t := &wt.Tabs[j]
				for j := range t.Panes {
					p := &t.Panes[j]
					if p.ID == id {
						return &s.Spaces[i]
					}
				}
			}
		}
	}
	sp, _, _ := s.tryTabOfPane(id)
	return sp
}

func CommandFiles(command string) []string {
	var out []string
	for _, m := range commandFileRE.FindAllStringSubmatch(command, -1) {
		f := strings.TrimPrefix(m[1], "./")
		if !slices.Contains(out, f) {
			out = append(out, f)
		}
	}
	if !slices.Contains(out, ".bento/space.yml") {
		out = append(out, ".bento/space.yml")
	}
	return out
}

var commandFileRE = regexp.MustCompile(`(?:^|[\s"'=(])((?:\./)?[\w.-]+(?:/[\w.-]+)*\.(?:md|txt|ya?ml|toml|json|sh))\b`)
