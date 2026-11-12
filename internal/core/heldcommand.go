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
	PaneID  ID
	Command string
}

type StartHeldAgent struct {
	PaneID ID
	Answer ScriptAnswer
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
		p.HeldCommand = c.Command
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
		p.HeldCommand = ""
		if ag := a.s.agentByPane(c.PaneID); ag != nil {
			ag.StartHeld = false
			a.emit(AgentWaitingChanged{ag.ID})
		}
		a.emit(SandboxSettingsChanged{})
		a.emit(HeldAgentStartRequested{PaneID: c.PaneID, Once: once})
		return nil
	}
	return ErrUnknownCommand
}

func (s *State) spaceOfPane(id ID) *Space {
	for i := range s.Spaces {
		for _, wt := range s.Spaces[i].Worktrees {
			for _, t := range wt.Tabs {
				for _, p := range t.Panes {
					if p.ID == id {
						return &s.Spaces[i]
					}
				}
			}
		}
	}
	return nil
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
