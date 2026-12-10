package core

import (
	"errors"
	"fmt"
	"strings"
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
	if name[0] == '#' {
		return errors.New("a model's name can't start with #")
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '.', r == '_', r == ':', r == '/', r == '[', r == ']', r == '@', r == '-', r == '#':
		default:
			return fmt.Errorf("a model's name has only letters, digits and . _ : / [ ] @ # -, not %q", r)
		}
	}
	return nil
}

var SandboxGaps = map[string]map[SandboxType]string{}

func SandboxGap(word string, t SandboxType) string {
	if t == SandboxNone {
		return ""
	}
	return SandboxGaps[strings.TrimSpace(word)][t]
}

func AgentRunsIn(word string, t SandboxType) bool { return SandboxGap(word, t) == "" }

const AgentNotInstalled = "not installed"

func (s *State) NotInSandboxWords(word string, t SandboxType) string {
	return SandboxGap(word, t) + s.notInSandboxWayOut()
}

func (s *State) AgentRefusedInSandbox(name, word string, t SandboxType) string {
	return name + " doesn't run in " + t.Name() + ": " + SandboxGap(word, t) + s.notInSandboxWayOut()
}

func (s *State) notInSandboxWayOut() string {
	return " · " + s.KeyOf(KeyNewTab) + " › Agent with… opens it on your Mac"
}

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
