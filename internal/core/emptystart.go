package core

func (s *State) emptyStart(tabID ID) (*Worktree, bool) {
	_, wt, t := s.tab(tabID)
	if t == nil || !wt.Unnamed || wt.Removing || len(wt.Tabs) != 1 || len(t.Panes) != 1 {
		return nil, false
	}
	ag := s.agent(t.Panes[0].AgentID)
	if ag == nil || ag.TurnPrompted || ag.Prompted != nil || len(ag.Outbox) > 0 {
		return nil, false
	}
	return wt, true
}

func (a *applier) closeEmptyStart(tabID ID) bool {
	wt, ok := a.s.emptyStart(tabID)
	if !ok {
		return false
	}
	return a.removeWorktree(RemoveWorktree{ID: wt.ID, DeleteBranch: true, KeepDefaults: true, Undoable: true, OrClose: tabID}) == nil
}
