package core

type WorktreeKind uint8

const (
	WorktreeKept WorktreeKind = iota
	WorktreeMerged
	WorktreeNoAgents
)

func (s *State) WorktreeKind(id ID, merged bool) WorktreeKind {
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		if len(sp.Worktrees) > 0 && sp.Worktrees[0].ID == id {
			return WorktreeKept
		}
	}
	agents := false
	for _, a := range s.Agents {
		if a.WorktreeID != id {
			continue
		}
		if a.Status != Idle {
			return WorktreeKept
		}
		agents = true
	}
	switch {
	case merged:
		return WorktreeMerged
	case !agents:
		return WorktreeNoAgents
	}
	return WorktreeKept
}

type WorktreeKinds struct {
	kept, agents map[ID]bool
}

func (k *WorktreeKinds) Build(s *State) {
	if k.kept == nil {
		k.kept, k.agents = map[ID]bool{}, map[ID]bool{}
	}
	clear(k.kept)
	clear(k.agents)
	for i := range s.Spaces {
		if wts := s.Spaces[i].Worktrees; len(wts) > 0 {
			k.kept[wts[0].ID] = true
		}
	}
	for i := range s.Agents {
		a := &s.Agents[i]
		if a.Status != Idle {
			k.kept[a.WorktreeID] = true
		}
		k.agents[a.WorktreeID] = true
	}
}

func (k *WorktreeKinds) Kind(id ID, merged bool) WorktreeKind {
	switch {
	case k.kept[id]:
		return WorktreeKept
	case merged:
		return WorktreeMerged
	case !k.agents[id]:
		return WorktreeNoAgents
	}
	return WorktreeKept
}

func (s *State) HidesWorktree(id ID, kind WorktreeKind) bool {
	if id == s.ActiveWorktreeID {
		return false
	}
	f := s.Settings.Freshness
	return kind == WorktreeMerged && f.HideMerged || kind == WorktreeNoAgents && f.HideNoAgents
}

type (
	SetHideMergedWorktrees struct{ On bool }
	SetHideIdleWorktrees   struct{ On bool }
)

func (SetHideMergedWorktrees) isCommand() {}
func (SetHideIdleWorktrees) isCommand()   {}
