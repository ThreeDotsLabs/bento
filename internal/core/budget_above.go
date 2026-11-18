package core

func (s *State) BudgetAbove(owner BudgetOwner) (b Budget, ownerName string, ok bool) {
	var above []BudgetOwner
	switch owner.Kind {
	case BudgetOfAgent:
		ag := s.agent(owner.ID)
		if ag == nil {
			return Budget{}, "", false
		}
		above = []BudgetOwner{{Kind: BudgetOfWorktree, ID: ag.WorktreeID}, {Kind: BudgetOfSpace, ID: ag.SpaceID}}
	case BudgetOfWorktree:
		sp, wt := s.worktree(owner.ID)
		if wt == nil {
			return Budget{}, "", false
		}
		above = []BudgetOwner{{Kind: BudgetOfSpace, ID: sp.ID}}
	case BudgetOfSpace:
	default:
		return Budget{}, "", false
	}
	above = append(above, BudgetOwner{Kind: BudgetOfEverything})
	for _, o := range above {
		if b, ok := s.BudgetFor(o); ok {
			return b, s.budgetOwnerName(o), true
		}
	}
	return Budget{}, "", false
}
