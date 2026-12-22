package core

import (
	"errors"
	"fmt"
	"strings"
)

type Model struct {
	ID, Name string
}

type AgentModels struct {
	kind   AgentKind
	models []Model
}

func (m AgentModels) Kind() AgentKind { return m.kind }

func (m AgentModels) Models() []Model { return m.models }

func ModelsOf(kind AgentKind) (AgentModels, bool) {
	f, _ := FactsOf(kind)
	if !f.TakesModel {
		return AgentModels{}, false
	}
	return AgentModels{kind: f.Kind, models: f.Models}, true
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
	for i, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '.', r == '_', r == ':', r == '/', r == '[', r == ']', r == '@', r == '-', r == '#':
		case r == '~' && i > 0:
		default:
			return fmt.Errorf("a model's name has only letters, digits and . _ : / [ ] @ # - ~, not %q", r)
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
