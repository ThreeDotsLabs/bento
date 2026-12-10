package usage

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
)

func hostName(s *core.State, id core.ID) string {
	if h, ok := s.RemEnv(id); ok && h.Name != "" {
		return h.Name
	}
	return "a remote environment"
}

func RemEnvReportsWords(s *core.State, remEnv core.ID) string { return s.RemEnvReportsWords(remEnv) }

func RemEnvsSumWords(s *core.State, remEnvs []core.ID) string { return s.RemEnvsSumWords(remEnvs) }

func worktreeRemEnv(s *core.State, worktree core.ID) core.ID {
	if wt, ok := s.Worktree(worktree); ok {
		return wt.RemEnv
	}
	return ""
}

func AgentPartMark(s *core.State, agentID core.ID) string { return s.AgentPartMark(agentID) }

func DayWords(s *core.State, d core.APIDay) string {
	words := d.Words()
	if words == "" {
		return ""
	}
	if mark := RemEnvsSumWords(s, d.RemEnvs); mark != "" {
		words += " · " + mark
	}
	return words
}

func shareMark(s *core.State, by core.UsageBy, remEnvs []core.ID) string {
	if len(remEnvs) == 0 {
		return ""
	}
	if by != core.UsageBySpace && len(remEnvs) == 1 {
		return ", " + RemEnvReportsWords(s, remEnvs[0])
	}
	return ", " + RemEnvsSumWords(s, remEnvs)
}

func onRemEnvWords(s *core.State, remEnv core.ID) string {
	return "on " + hostName(s, remEnv) + ", " + RemEnvReportsWords(s, remEnv)
}
