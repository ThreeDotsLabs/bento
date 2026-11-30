package core

import (
	"errors"
	"fmt"
)

type Model struct {
	ID, Name string
}

type AgentModels interface {
	Kind() AgentKind
	Models() []Model
}

type claudeModels struct{}

func (claudeModels) Kind() AgentKind { return AgentClaude }
func (claudeModels) Models() []Model {
	return []Model{{ID: "fable", Name: "Fable"}, {ID: "opus", Name: "Opus"}, {ID: "sonnet", Name: "Sonnet"}, {ID: "haiku", Name: "Haiku"}}
}

type codexModels struct{}

func (codexModels) Kind() AgentKind { return AgentCodex }

func (codexModels) Models() []Model { return nil }

type opencodeModels struct{}

func (opencodeModels) Kind() AgentKind { return AgentOpencode }

func (opencodeModels) Models() []Model { return nil }

var agentModels = []AgentModels{claudeModels{}, codexModels{}, opencodeModels{}}

func ModelsOf(kind AgentKind) (AgentModels, bool) {
	if kind == "" {
		kind = AgentClaude
	}
	for _, m := range agentModels {
		if m.Kind() == kind {
			return m, true
		}
	}
	return nil, false
}

func ModelLabel(kind AgentKind, id string) string {
	if m, ok := ModelsOf(kind); ok {
		for _, known := range m.Models() {
			if known.ID == id {
				return known.Name
			}
		}
	}
	return id
}

const ModelMaxLen = 100

func CheckModel(name string) error {
	if name == "" {
		return nil
	}
	if len(name) > ModelMaxLen {
		return fmt.Errorf("a model's name is at most %d characters", ModelMaxLen)
	}
	if name[0] == '-' {
		return errors.New("a model's name can't start with -")
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '.', r == '_', r == ':', r == '/', r == '[', r == ']', r == '@', r == '-':
		default:
			return fmt.Errorf("a model's name has only letters, digits and . _ : / [ ] @ -, not %q", r)
		}
	}
	return nil
}

func AgentRunsInSandbox(word string) bool {
	return word == string(AgentClaude) || word == string(AgentCodex)
}

func AgentRunsIn(word string, t SandboxType) bool {
	if word == string(AgentOpencode) {
		return t == SandboxMac
	}
	return AgentRunsInSandbox(word)
}

const AgentNotInstalled = "not installed"

func NotInSandboxWords(sandbox string) string {
	return "Doesn't run in " + sandbox + " yet" + notInSandboxWayOut
}

func AgentRefusedInSandbox(name, sandbox string) string {
	return name + " doesn't run in " + sandbox + " yet" + notInSandboxWayOut
}

const notInSandboxWayOut = " · ⌘T › Agent with… opens it on your Mac"

func (s *State) AgentNameOf(word string) string {
	for _, f := range s.AgentCandidates() {
		if f.Word == word {
			return f.Name
		}
	}
	return word
}

type ListedModel struct {
	Ref, Name, Provider, ProviderName string
	Variants                          []string
	Released                          int64
}
