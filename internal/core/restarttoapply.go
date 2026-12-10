package core

import (
	"github.com/ThreeDotsLabs/bento/internal/semver"
)

func (s *State) RestartToApply(pane ID) bool {
	ag := s.agentByPane(pane)
	if ag == nil {
		return false
	}
	_, wt := s.worktree(ag.WorktreeID)
	if wt == nil || wt.RemEnv == "" {
		return false
	}
	h := s.remEnv(wt.RemEnv)
	p := s.pane(pane)
	return h != nil && p != nil && len(Lacks(RemEnvChanges, p.StartedUnder.Version, h.ServerVersion(), ForAgents)) > 0
}

func (a *applier) startedBeforeUpdate(remEnv ID, from, to semver.Version) {
	if from.IsZero() || !from.Less(to) {
		return
	}
	a.rollLagging(remEnv, from)
	if r := a.rolling(remEnv); r != nil && from.MajorBelow(to) {
		a.rollNow(r, true, "")
	}
}
