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

func ResumesNow(s *core.State, ag core.Agent) bool {
	return Resumable(s, ag) && s.ResumeOff(&ag) == ""
}

func ResumeOff(s *core.State, agents []core.Agent) string {
	why := ""
	for i := range agents {
		w := s.ResumeOff(&agents[i])
		if w == "" {
			return ""
		}
		if why == "" {
			why = w
		}
	}
	return why
}
