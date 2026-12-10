package core

import "time"

const PaneUsage PaneKind = "usage"

const UsageTabTitle = "Usage"

func usageTabOf(wt *Worktree) *Tab {
	for i := range wt.Tabs {
		if t := &wt.Tabs[i]; t.Kind() == PaneUsage {
			return t
		}
	}
	return nil
}

func (s *State) usageTabAnywhere() (*Space, *Worktree, *Tab) {
	if sp, wt := s.worktree(s.ActiveWorktreeID); wt != nil {
		if t := usageTabOf(wt); t != nil {
			return sp, wt, t
		}
	}
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		for j := range sp.Worktrees {
			if t := usageTabOf(&sp.Worktrees[j]); t != nil {
				return sp, &sp.Worktrees[j], t
			}
		}
	}
	return nil, nil, nil
}

func (a *applier) applyUsageTab(cmd Command) error {
	if _, ok := cmd.(OpenUsageTab); !ok {
		return ErrUnknownCommand
	}
	a.lookAtLimits()
	if sp, wt, t := a.s.usageTabAnywhere(); t != nil {
		a.setSelection(sp.ID, wt.ID, t.ID)
		return nil
	}
	_, wt := a.s.worktree(a.s.ActiveWorktreeID)
	if wt == nil {
		return ValidationError{"no worktree is open: the Usage tab opens in one"}
	}
	a.addTab(a.s.homeOf(wt), Tab{ID: a.s.newID("tab"), Title: UsageTabTitle}, PaneUsage, "", "")
	return nil
}

type usagePlace struct{ oneTab }

func (usagePlace) open(a *applier, sp *Space, wt *Worktree, p NavPlace) error {
	a.lookAtLimits()
	if osp, owt, t := a.s.usageTabAnywhere(); t != nil {
		a.setSelection(osp.ID, owt.ID, t.ID)
		return nil
	}
	a.insertTab(a.s.homeOf(wt), Tab{ID: a.freeTabID(p.TabID), Title: UsageTabTitle}, PaneUsage, "", "", "", -1, nil)
	a.setSelection(sp.ID, wt.ID, usageTabOf(wt).ID)
	return nil
}

func (usagePlace) opens(*State, *Worktree, RecentTab) bool { return true }

func (a *applier) noteUsageTab() {
	for _, e := range a.events {
		switch e.(type) {
		case UsageChanged, AccountUsageChanged, UsageRecordChanged, UsageRecorded,
			BudgetsChanged, UsageHoldChanged, SettingsChanged,
			AccountsChanged, SpaceAccountChanged, PaneAccountChanged,
			AgentAttached, AgentDetached, AgentStatusChanged, PaneClosed, PaneChanged,
			SpaceCreated, SpaceClosed, WorktreeCreated, WorktreeRemoved, Renamed, Reordered:
			a.s.UsageTabRev++
			return
		}
	}
}

func (s *State) AgentPartOn(account ID, lim UsageLimit, agentID ID, now time.Time) float64 {
	return s.partOf(account, lim, agentID, now)
}

func (s *State) AgentLatelyOn(account ID, limitKey string, agentID ID, window time.Duration, now time.Time) float64 {
	used, _ := s.usedWithin(account, limitKey, agentID, window, now)
	return used + s.waitingPart(account, limitKey, agentID)
}

func (s *State) AgentWaitingOn(account ID, limitKey string, agentID ID) float64 {
	return s.waitingPart(account, limitKey, agentID)
}

func TightestWeek(limits []UsageLimit) (UsageLimit, bool) {
	var best UsageLimit
	found := false
	for _, l := range limits {
		if l.Weekly() && (!found || l.Percent > best.Percent) {
			best, found = l, true
		}
	}
	return best, found
}
