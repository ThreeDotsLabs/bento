package core

import (
	"path/filepath"
	"slices"
	"strings"
)

type AgentKind string

const (
	AgentClaude AgentKind = "claude"
	AgentCodex  AgentKind = "codex"
)

func AgentKindOf(command string) AgentKind {
	for _, word := range strings.Fields(command) {
		if filepath.Base(strings.Trim(word, `"'`)) == string(AgentCodex) {
			return AgentCodex
		}
	}
	return AgentClaude
}

func AgentKindOfName(name string) AgentKind {
	if strings.TrimSpace(name) == string(AgentCodex) {
		return AgentCodex
	}
	return AgentClaude
}

func (k AgentKind) Name() string {
	if k == "" {
		return string(AgentClaude)
	}
	return string(k)
}

func (k AgentKind) Display() string {
	if k == AgentCodex {
		return "Codex"
	}
	return "Claude Code"
}

type SetAgentName struct {
	AgentID ID
	Name    string
}

func (SetAgentName) isCommand() {}

func (a *applier) setAgentName(c SetAgentName) error {
	ag := a.s.agent(c.AgentID)
	if ag == nil {
		return NotFoundError{"agent", c.AgentID}
	}
	name := strings.TrimSpace(c.Name)
	if name != "" {
		if p := a.s.pane(ag.PaneID); p != nil {
			p.AgentRan = AgentKind(name)
		}
	}
	if name == "" || name == ag.Name {
		return nil
	}
	old := ag.Name
	ag.Name = name
	if p := a.s.pane(ag.PaneID); p != nil && (p.Name == old || p.Name == "") {
		p.Name = name
	}
	a.emit(PaneChanged{ag.PaneID})
	if a.s.Settings.FixedAgentTitles {
		if _, _, t := a.s.tab(ag.TabID); t != nil && t.Title == old && !t.Renamed {
			t.Title = ""
		}
		a.fixAgentTitle(ag)
	}
	return nil
}

type FoundAgent struct {
	Word    string
	Name    string
	Path    string
	BuiltIn bool
}

func (f FoundAgent) Installed() bool { return f.Path != "" }

func (s *State) AgentCandidates() []FoundAgent {
	out := []FoundAgent{
		{Word: string(AgentClaude), Name: AgentClaude.Display(), BuiltIn: true},
		{Word: string(AgentCodex), Name: AgentCodex.Display(), BuiltIn: true},
	}
	for _, t := range s.Settings.AgentTypes {
		name := t.Name
		if name == "" {
			name = t.Command
		}
		out = append(out, FoundAgent{Word: t.Command, Name: name})
	}
	return out
}

func (s *State) AgentOffered(word string) bool {
	return !slices.Contains(s.Settings.AgentsNotOffered, word)
}

type SetAgentsOffered struct{ NotOffered []string }

func (SetAgentsOffered) isCommand() {}

func (a *applier) setAgentsOffered(c SetAgentsOffered) error {
	var words []string
	for _, w := range c.NotOffered {
		if w = strings.TrimSpace(w); w != "" && !slices.Contains(words, w) {
			words = append(words, w)
		}
	}
	slices.Sort(words)
	a.s.Settings.AgentsNotOffered = words
	a.emit(SettingsChanged{})
	return nil
}

func NotInSandboxYet(name string) string {
	return name + " doesn't run in a sandbox yet (planned). Set this space to No sandbox in Space Settings, or open " + name + " with ⌘T › Agent with…, which runs it on the Mac"
}

func SandboxAgentCommand(sb Sandbox, command string) (words, from string) {
	if c := strings.TrimSpace(sb.Agent); c != "" {
		return c, CommandFromSandboxing
	}
	command = strings.TrimSpace(command)
	fields := strings.Fields(command)
	if len(fields) == 0 {
		return "", CommandFromAgents
	}
	if sb.Type == SandboxMac {
		return command, CommandFromAgents
	}
	kind := AgentKindOf(command)
	if filepath.Base(fields[0]) != kind.Name() {
		if kind == AgentCodex {
			return kind.Name(), CommandFromAgents
		}
		return "", CommandFromAgents
	}
	return strings.TrimSpace(kind.Name() + " " + strings.TrimSpace(strings.TrimPrefix(command, fields[0]))), CommandFromAgents
}
