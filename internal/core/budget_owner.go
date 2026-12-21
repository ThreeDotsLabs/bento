package core

import "slices"

func (s *State) BudgetOwnerHere(owner BudgetOwner) bool {
	switch owner.Kind {
	case BudgetOfAgent:
		return s.agent(owner.ID) != nil
	case BudgetOfWorktree:
		_, wt := s.worktree(owner.ID)
		return wt != nil
	case BudgetOfSpace:
		return s.space(owner.ID) != nil
	}
	return true
}

func (a *applier) pruneBudgets() {
	if !slices.ContainsFunc(a.s.Budgets, func(b Budget) bool { return b.Owner.Kind != BudgetOfEverything }) {
		return
	}
	var gone []ID
	a.s.Budgets = slices.DeleteFunc(a.s.Budgets, func(b Budget) bool {
		if a.s.budgetOwnerKept(b.Owner) {
			return false
		}
		gone = append(gone, b.ID)
		return true
	})
	if len(gone) == 0 {
		return
	}
	a.s.Allowances = slices.DeleteFunc(a.s.Allowances, func(al Allowance) bool { return slices.Contains(gone, al.BudgetID) })
	a.emit(BudgetsChanged{})
}

func (s *State) budgetOwnerKept(owner BudgetOwner) bool {
	if s.BudgetOwnerHere(owner) {
		return true
	}
	switch owner.Kind {
	case BudgetOfAgent:
		return s.agentKept(owner.ID)
	case BudgetOfWorktree:
		return s.worktreeKept(owner.ID)
	case BudgetOfSpace:
		return slices.ContainsFunc(s.ClosedSpaces, func(c ClosedSpace) bool { return c.Space.ID == owner.ID })
	}
	return true
}

func (s *State) agentKept(id ID) bool {
	if recentHoldsAgent(s.Recent, id) || removedHoldAgent(s.Removed, id) {
		return true
	}
	for _, c := range s.ClosedSpaces {
		if agentsHold(c.Agents, id) || recentHoldsAgent(c.Recent, id) || removedHoldAgent(c.Removed, id) {
			return true
		}
	}
	return slices.ContainsFunc(s.WorktreeMoves, func(m WorktreeMove) bool {
		return m.Agent != nil && m.Agent.WasAgent != nil && m.Agent.WasAgent.ID == id
	})
}

func (s *State) worktreeKept(id ID) bool {
	removed := func(r RemovedWorktree) bool { return r.Worktree.ID == id }
	if slices.ContainsFunc(s.Removed, removed) {
		return true
	}
	return slices.ContainsFunc(s.ClosedSpaces, func(c ClosedSpace) bool {
		return slices.ContainsFunc(c.Space.Worktrees, func(wt Worktree) bool { return wt.ID == id }) ||
			slices.ContainsFunc(c.Removed, removed)
	})
}

func agentsHold(ags []Agent, id ID) bool {
	return slices.ContainsFunc(ags, func(ag Agent) bool { return ag.ID == id })
}

func recentHoldsAgent(rs []RecentTab, id ID) bool {
	return slices.ContainsFunc(rs, func(r RecentTab) bool { return agentsHold(r.Agents, id) })
}

func removedHoldAgent(rs []RemovedWorktree, id ID) bool {
	return slices.ContainsFunc(rs, func(r RemovedWorktree) bool {
		return agentsHold(r.Agents, id) || recentHoldsAgent(r.Recent, id)
	})
}
