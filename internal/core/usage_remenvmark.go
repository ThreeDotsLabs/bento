package core

import "fmt"

func (s *State) remEnvMarkName(id ID) string {
	if h, ok := s.RemEnv(id); ok {
		return h.Name
	}
	return ""
}

func (s *State) RemEnvReportsWords(remEnv ID) string {
	name := s.remEnvMarkName(remEnv)
	if name == "" {
		return "as that remote environment reported it"
	}
	return "as " + name + " reports it"
}

func (s *State) RemEnvsSumWords(remEnvs []ID) string {
	name := func(id ID) string {
		if n := s.remEnvMarkName(id); n != "" {
			return n
		}
		return "a remote environment"
	}
	switch len(remEnvs) {
	case 0:
		return ""
	case 1:
		return "with what " + name(remEnvs[0]) + " reports"
	case 2:
		return "with what " + name(remEnvs[0]) + " and " + name(remEnvs[1]) + " report"
	}
	return fmt.Sprintf("with what %d remote environments report", len(remEnvs))
}

func (s *State) AgentRemEnv(agentID ID) ID {
	ag := s.agent(agentID)
	if ag == nil {
		return ""
	}
	if _, wt := s.worktree(ag.WorktreeID); wt != nil {
		return wt.RemEnv
	}
	return ""
}

func (s *State) AgentPartMark(agentID ID) string {
	if h := s.AgentRemEnv(agentID); h != "" {
		return ", " + s.RemEnvReportsWords(h)
	}
	return ""
}
