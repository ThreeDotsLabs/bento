package core

import (
	"cmp"
	"maps"
	"slices"
)

func (a *applier) moveUsage(from, to *Agent) {
	s := a.s
	for i := range s.Usage.Shares {
		if s.Usage.Shares[i].AgentID == from.ID {
			s.Usage.Shares[i].AgentID = to.ID
		}
	}
	for i := range s.Usage.Pending {
		if s.Usage.Pending[i].AgentID == from.ID {
			s.Usage.Pending[i].AgentID = to.ID
		}
	}
	s.moveLately(from.ID, to.ID)
	if len(from.UsedBefore) > 0 {
		used := maps.Clone(from.UsedBefore)
		for key, p := range to.UsedBefore {
			used[key] += p
		}
		to.UsedBefore = used
	}
	if to.UsageSaid == nil {
		to.UsageSaid, from.UsageSaid = from.UsageSaid, nil
	}
	for i := range s.Allowances {
		if s.Allowances[i].AgentID == from.ID {
			s.Allowances[i].AgentID = to.ID
		}
	}
	own := BudgetOwner{Kind: BudgetOfAgent, ID: to.ID}
	if _, has := s.BudgetFor(own); !has {
		for i := range s.Budgets {
			if s.Budgets[i].Owner == (BudgetOwner{Kind: BudgetOfAgent, ID: from.ID}) {
				s.Budgets[i].Owner = own
			}
		}
	}
	a.emit(BudgetsChanged{})
}

func (s *State) moveLately(from, to ID) {
	var gone []UsageLately
	s.UsageLately = slices.DeleteFunc(s.UsageLately, func(l UsageLately) bool {
		if l.AgentID != from {
			return false
		}
		gone = append(gone, l)
		return true
	})
	for _, l := range gone {
		has := s.latelyOf(to, l.AccountID, l.Limit)
		if has == nil {
			l.AgentID = to
			s.UsageLately = append(s.UsageLately, l)
			continue
		}
		slots := slices.Clone(l.Slots)
		for _, sl := range has.Slots {
			if i := slices.IndexFunc(slots, func(x UsageSlot) bool { return x.Slot == sl.Slot }); i >= 0 {
				slots[i].Percent += sl.Percent
			} else {
				slots = append(slots, sl)
			}
		}
		slices.SortFunc(slots, func(x, y UsageSlot) int { return cmp.Compare(x.Slot, y.Slot) })
		has.Slots = slots
	}
}
