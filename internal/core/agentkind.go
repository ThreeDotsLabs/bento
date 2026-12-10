package core

import (
	"path/filepath"
	"slices"
	"strings"
)

type AgentKind string

const (
	AgentClaude   AgentKind = "claude"
	AgentCodex    AgentKind = "codex"
	AgentOpencode AgentKind = "opencode"
)

var BuiltInAgents = []AgentKind{AgentClaude, AgentCodex, AgentOpencode}

func (k AgentKind) BuiltIn() bool { return slices.Contains(BuiltInAgents, k) }

func AgentKindOf(command string) AgentKind {
	if k, ok := ownTypeKind(command); ok {
		return k
	}
	for _, word := range strings.Fields(command) {
		switch k := AgentKind(filepath.Base(strings.Trim(word, `"'`))); k {
		case AgentCodex, AgentOpencode:
			return k
		}
	}
	return AgentClaude
}

func BuiltInAgentWord(command string) bool {
	return AgentKind(strings.TrimSpace(command)).BuiltIn()
}

func AgentKindOfName(name string) AgentKind {
	if k, ok := ownTypeKind(name); ok {
		return k
	}
	switch k := AgentKind(strings.TrimSpace(name)); k {
	case AgentCodex, AgentOpencode:
		return k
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
	switch k {
	case AgentCodex:
		return "Codex"
	case AgentOpencode:
		return "OpenCode"
	}
	return "Claude Code"
}

func (k AgentKind) signInName() string {
	switch k {
	case AgentCodex:
		return "ChatGPT"
	case AgentOpencode:
		return "OpenCode"
	}
	return "Claude"
}

func (s *State) newAgentName(sp *Space, command string) string {
	if strings.TrimSpace(command) != "" {
		return s.AgentTypeOf(command).Name()
	}
	if sp != nil && sp.AgentRuns != "" {
		return sp.AgentRuns.Name()
	}
	if pick := s.NewSpaceAgentNow(); pick.Known() {
		return s.AgentWordKind(pick.Word).Name()
	}
	return AgentClaude.Name()
}

type SetAgentName struct {
	AgentID   ID
	Name      string
	SpaceRuns bool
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
		if sp := a.s.space(ag.SpaceID); c.SpaceRuns && sp != nil {
			sp.AgentRuns = AgentKind(name)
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
	if _, _, t := a.s.tab(ag.TabID); t != nil && t.Title == old && !t.Renamed {
		t.Title = ""
		if !a.s.Settings.FixedAgentTitles {
			t.Title = name
			a.emit(Renamed{t.ID})
		}
	}
	if a.s.Settings.FixedAgentTitles {
		a.fixAgentTitle(ag)
	}
	return nil
}

type FoundAgent struct {
	Word    string
	Name    string
	Path    string
	BuiltIn bool
	Version string
}

func (f FoundAgent) Installed() bool { return f.Path != "" }

func (s *State) AgentCandidates() []FoundAgent {
	out := make([]FoundAgent, 0, len(BuiltInAgents)+len(s.Settings.AgentTypes))
	for _, k := range BuiltInAgents {
		out = append(out, FoundAgent{Word: string(k), Name: k.Display(), BuiltIn: true})
	}
	for _, t := range s.Settings.AgentTypes {
		name := t.Name
		if name == "" {
			name = t.Command
		}
		word := t.Command
		switch {
		case t.Command == string(AgentClaude) || t.Command == string(AgentCodex):
			continue
		case BuiltInAgentWord(t.Command):
			word, name = OwnTypeKey(t.Command), name+" (your type)"
		}
		out = append(out, FoundAgent{Word: word, Name: name})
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

func (s *State) NotInSandbox(name, word string, t SandboxType) string {
	return name + " doesn't run in " + t.Name() + ": " + SandboxGap(word, t) + ". Set this space to No sandbox in Space Settings, or open " + name + " with " + s.KeyOf(KeyNewTab) + " › Agent with…, which runs it on the Mac"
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

const OwnTypePrefix = "type:"

func OwnTypeKey(command string) string { return OwnTypePrefix + strings.TrimSpace(command) }

func ownTypeKind(command string) (AgentKind, bool) {
	c := strings.TrimSpace(command)
	if strings.HasPrefix(c, OwnTypePrefix) && !strings.ContainsAny(c, " \t") {
		return AgentKind(c), true
	}
	return "", false
}

func OwnTypeCommand(command string) string {
	if k, ok := ownTypeKind(command); ok {
		return strings.TrimPrefix(string(k), OwnTypePrefix)
	}
	return command
}

func (k AgentKind) holds(a Account) bool {
	if a.Agent.Name() == k.Name() {
		return true
	}
	cmd, ok := strings.CutPrefix(string(k), OwnTypePrefix)
	return ok && a.Agent.Name() == cmd
}
