package core

import (
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/said"
)

type AgentInstall struct {
	Word, Line string
	Running    bool
	Output     string
	End        AgentInstallEnd
	Why        string
	From       AgentInstallFrom
}

type AgentInstallEnd int

const (
	AgentInstallGoing AgentInstallEnd = iota
	AgentInstalled
	AgentInstallFailed
	AgentInstallNotFound
)

type AgentInstallFrom int

const (
	AgentInstallFromNewSpace AgentInstallFrom = iota
	AgentInstallFromStartScreen
)

const AgentInstallLines = 6

func (s *State) AgentInstallOf(word string) (AgentInstall, bool) {
	i := slices.IndexFunc(s.AgentInstalls, func(in AgentInstall) bool { return in.Word == word })
	if i < 0 {
		return AgentInstall{}, false
	}
	return s.AgentInstalls[i], true
}

func (s *State) AgentInstallRunning() (AgentInstall, bool) {
	for _, in := range s.AgentInstalls {
		if in.Running {
			return in, true
		}
	}
	return AgentInstall{}, false
}

type InstallAgent struct {
	Word string
	From AgentInstallFrom
}

func (InstallAgent) isCommand() {}

type AgentInstallPrinted struct{ Word, Output string }

func (AgentInstallPrinted) isCommand() {}

type AgentInstallEnded struct {
	Word string
	End  AgentInstallEnd
	Why  string
}

func (AgentInstallEnded) isCommand() {}

type AgentInstallAsked struct {
	Word, Line string
	From       AgentInstallFrom
}

func (AgentInstallAsked) isEvent() {}

func (a *applier) applyAgentInstall(cmd Command) error {
	switch c := cmd.(type) {
	case InstallAgent:
		line := AgentInstallLine(c.Word)
		if line == "" {
			return ValidationError{c.Word + " has no install line bento can run: install it yourself"}
		}
		if in, ok := a.s.AgentInstallRunning(); ok {
			if in.Word == c.Word {
				return nil
			}
			return ValidationError{"wait for " + a.s.AgentWordName(in.Word) + " to finish installing"}
		}
		in := AgentInstall{Word: c.Word, Line: line, Running: true, From: c.From}
		if i := slices.IndexFunc(a.s.AgentInstalls, func(x AgentInstall) bool { return x.Word == c.Word }); i >= 0 {
			a.s.AgentInstalls[i] = in
		} else {
			a.s.AgentInstalls = append(a.s.AgentInstalls, in)
		}
		a.emit(AgentInstallAsked{Word: c.Word, Line: line, From: c.From})
	case AgentInstallPrinted:
		if in := a.s.agentInstall(c.Word); in != nil && in.Running {
			in.Output = said.Tail(c.Output, AgentInstallLines)
		}
	case AgentInstallEnded:
		if in := a.s.agentInstall(c.Word); in != nil && in.Running {
			in.Running, in.End, in.Why = false, c.End, c.Why
		}
	}
	return nil
}

func (s *State) agentInstall(word string) *AgentInstall {
	i := slices.IndexFunc(s.AgentInstalls, func(in AgentInstall) bool { return in.Word == word })
	if i < 0 {
		return nil
	}
	return &s.AgentInstalls[i]
}
