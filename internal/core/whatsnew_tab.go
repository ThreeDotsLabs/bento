package core

const PaneWhatsNew PaneKind = "whats-new"

const WhatsNewTabTitle = "What's New"

type OpenWhatsNew struct{}

func (OpenWhatsNew) isCommand() {}

func whatsNewTabOf(wt *Worktree) *Tab {
	for i := range wt.Tabs {
		if t := &wt.Tabs[i]; t.Kind() == PaneWhatsNew {
			return t
		}
	}
	return nil
}

func (s *State) whatsNewTabAnywhere() (*Space, *Worktree, *Tab) {
	if sp, wt := s.worktree(s.ActiveWorktreeID); wt != nil {
		if t := whatsNewTabOf(wt); t != nil {
			return sp, wt, t
		}
	}
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		for j := range sp.Worktrees {
			if t := whatsNewTabOf(&sp.Worktrees[j]); t != nil {
				return sp, &sp.Worktrees[j], t
			}
		}
	}
	return nil, nil, nil
}

func (a *applier) applyWhatsNewTab(cmd Command) error {
	if _, ok := cmd.(OpenWhatsNew); !ok {
		return ErrUnknownCommand
	}
	if sp, wt, t := a.s.whatsNewTabAnywhere(); t != nil {
		a.setSelection(sp.ID, wt.ID, t.ID)
		return nil
	}
	_, wt := a.s.worktree(a.s.ActiveWorktreeID)
	if wt == nil {
		return ValidationError{"no worktree is open: the What's New tab opens in one"}
	}
	a.addTab(a.s.homeOf(wt), Tab{ID: a.s.newID("tab"), Title: WhatsNewTabTitle}, PaneWhatsNew, "", "")
	return nil
}

type whatsNewPlace struct{ oneTab }

func (whatsNewPlace) open(a *applier, sp *Space, wt *Worktree, p NavPlace) error {
	if osp, owt, t := a.s.whatsNewTabAnywhere(); t != nil {
		a.setSelection(osp.ID, owt.ID, t.ID)
		return nil
	}
	a.insertTab(a.s.homeOf(wt), Tab{ID: a.freeTabID(p.TabID), Title: WhatsNewTabTitle}, PaneWhatsNew, "", "", "", -1, nil)
	a.setSelection(sp.ID, wt.ID, whatsNewTabOf(wt).ID)
	return nil
}

func (whatsNewPlace) opens(*State, *Worktree, RecentTab) bool { return true }
