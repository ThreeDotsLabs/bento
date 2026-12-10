package uiview

import "github.com/ThreeDotsLabs/bento/internal/core"

type FocusArea int

const (
	AreaPane FocusArea = iota
	AreaSpaces
	AreaAgents
	AreaCommit
	AreaPulls
	AreaConcierge
	AreaFind
	AreaFiles
	AreaCompose
	AreaOverview
	AreaTerminal
	AreaFeedback
)

type Sink struct {
	Cmds   []core.Command
	Before func()
	Each   func(core.Command)
	Hold   func(core.Command) bool
}

func (s *Sink) Push(cmd core.Command) {
	if s.Hold != nil && s.Hold(cmd) {
		return
	}
	if s.Before != nil {
		s.Before()
	}
	if s.Each != nil {
		s.Each(cmd)
	}
	s.Cmds = append(s.Cmds, cmd)
}

func (s *Sink) Drain() []core.Command {
	out := s.Cmds
	s.Cmds = nil
	return out
}
