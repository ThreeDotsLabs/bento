package uiview

import "github.com/ThreeDotsLabs/bento/internal/core"

func Resumable(s *core.State, ag core.Agent) bool {
	if ag.Status != core.Interrupted || ag.Resuming {
		return false
	}
	if _, waits := s.StoppedWith(&ag); waits {
		return false
	}
	_, didnt := s.DidntStart(ag.PaneID)
	return !didnt
}
