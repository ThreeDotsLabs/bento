package core

type WayOnError struct {
	ValidationError
	Label string
	Cmd   Command
	Alone bool
}

func (e WayOnError) Unwrap() error { return e.ValidationError }

type MadeForMove struct {
	Pane       ID     `json:"pane"`
	From       ID     `json:"from,omitempty"`
	Source     ID     `json:"source,omitempty"`
	Head       string `json:"head,omitempty"`
	Move       ID     `json:"move,omitempty"`
	MadeBranch bool   `json:"madeBranch,omitempty"`
}

func (s *State) MoveHolds(wtID ID) string {
	if wtID == "" {
		return ""
	}
	if m, ok := s.LeftMoveOn(wtID); ok {
		return m.Words()
	}
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		for i := range sp.Worktrees {
			wt := &sp.Worktrees[i]
			for i := range wt.Tabs {
				tab := &wt.Tabs[i]
				for i := range tab.Panes {
					p := &tab.Panes[i]
					c := p.ContinueNext
					if c == nil || !c.Moves {
						continue
					}
					who := s.moverName(p.ID)
					if wt.ID == wtID || c.From == wtID {
						return who + " moves from here to " + s.placeOfWorktree(c.WorktreeID, wt.RemEnv, true) + ": cancel the move first"
					}
					if c.WorktreeID == wtID {
						return "made for " + who + "'s move from " + s.placeName(wt.RemEnv) + ": cancel the move first"
					}
				}
			}
		}
	}
	if s.worktreeMoving(wtID) {
		for _, m := range s.WorktreeMoves {
			if m.WorktreeID == wtID {
				return "it moves to " + s.placeName(m.RemEnv) + " now: wait for the move to end"
			}
		}
		return "it moves to another place now: wait for the move to end"
	}
	for _, m := range s.WorktreeMoves {
		if m.Target == wtID {
			return "made for " + m.Name + "'s move from " + s.placeName(m.From) + ": wait for the move to end"
		}
	}
	_, wt := s.worktree(wtID)
	if wt != nil && wt.MadeFor != nil {
		if _, _, _, ok := s.Pane(wt.MadeFor.Pane); ok {
			return "made for " + s.moverName(wt.MadeFor.Pane) + "'s move from " + s.placeName(wt.MadeFor.From) + ": cancel the move first"
		}
	}
	return ""
}

type LeftMove struct {
	Who                string
	From, To           string
	Finish             Command
	Running, Finishing bool
}

func (s *State) LeftMoveOn(wtID ID) (LeftMove, bool) {
	if wtID == "" {
		return LeftMove{}, false
	}
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		for i := range sp.Worktrees {
			wt := &sp.Worktrees[i]
			for i := range wt.Tabs {
				tab := &wt.Tabs[i]
				for i := range tab.Panes {
					p := &tab.Panes[i]
					c := p.ContinueNext
					if c == nil || !c.Moves || !c.Phase.Left() || (wt.ID != wtID && c.From != wtID && c.WorktreeID != wtID) {
						continue
					}
					to := s.placeName(c.To)
					if _, target := s.worktree(c.WorktreeID); target != nil {
						to = s.placeName(target.RemEnv)
					}
					return LeftMove{Who: s.moverName(p.ID), From: s.moveFrom(*c), To: to, Finish: FinishLeftMove{PaneID: p.ID},
						Running: c.Running, Finishing: c.Finishing}, true
				}
			}
		}
	}
	for _, m := range s.WorktreeMoves {
		if (m.WorktreeID == wtID || m.Target == wtID) && m.Phase.Left() {
			return LeftMove{Who: m.Name, From: s.placeName(m.From), To: s.placeName(m.RemEnv), Finish: FinishWorktreeMove{WorktreeID: m.WorktreeID},
				Running: m.Running, Finishing: m.Finishing}, true
		}
	}
	return LeftMove{}, false
}

func (s *State) LeftMoveOfTab(tab ID) (LeftMove, bool) {
	for _, m := range s.WorktreeMoves {
		if m.Agent != nil && tab != "" && m.Agent.Tab == tab && m.Phase.Left() {
			return s.LeftMoveOn(m.WorktreeID)
		}
	}
	return LeftMove{}, false
}

func (m LeftMove) FinishLabel() string { return "Finish the Move to " + m.To }

func (m LeftMove) Words() string {
	if m.Running || m.Finishing {
		return m.Who + "'s move to " + m.To + " isn't finished: its files are leaving " + m.From + ". Wait for it to end."
	}
	return m.Who + "'s move to " + m.To + " isn't finished: its files left " + m.From + ". " + m.FinishLabel() + " first."
}

func (m LeftMove) CancelWords() string {
	if m.Running || m.Finishing {
		return MoveLeavingWords(m.From)
	}
	return "Its files left " + m.From + ": it can't be stopped now. " + m.FinishLabel() + " goes on."
}

func (m LeftMove) Refused(words string) error {
	if m.Running || m.Finishing {
		return ValidationError{words}
	}
	return WayOnError{ValidationError: ValidationError{words}, Label: m.FinishLabel(), Cmd: m.Finish}
}

func (s *State) moveHoldsRefused(wtID ID) error {
	if m, ok := s.LeftMoveOn(wtID); ok {
		return m.Refused(m.Words())
	}
	if why := s.MoveHolds(wtID); why != "" {
		return ValidationError{why}
	}
	return nil
}

func (s *State) moverName(pane ID) string {
	if ag, ok := s.AgentForPane(pane); ok && ag.Name != "" {
		return ag.Name
	}
	return "the agent"
}

func (s *State) placeOfWorktree(id, from ID, other bool) string {
	if _, wt := s.worktree(id); wt != nil {
		return s.placeName(wt.RemEnv)
	}
	if other && from == "" {
		return "another place"
	}
	return s.placeName("")
}

func (s *State) PlaceSilentWhy(wtID ID) string {
	_, wt := s.worktree(wtID)
	if wt == nil || !s.WorktreePlace(*wt).remote() {
		return ""
	}
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		for i := range sp.Worktrees {
			w := &sp.Worktrees[i]
			if w.RemEnv != wt.RemEnv {
				continue
			}
			for i := range w.Tabs {
				t := &w.Tabs[i]
				for i := range t.Panes {
					p := &t.Panes[i]
					if p.RemEnvLinkDown {
						return s.placeName(wt.RemEnv) + " doesn't answer: bento can't see what is in " + wt.DisplayName()
					}
				}
			}
		}
	}
	return ""
}
