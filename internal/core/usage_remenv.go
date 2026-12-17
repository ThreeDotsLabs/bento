package core

import (
	"fmt"
	"time"
)

type RemEnvAllowance struct {
	Held      bool
	Sentence  string
	Limitless bool
	Left      float64
	AtLimit   string
	Ended     string
}

func (s *State) RemEnvAllowance(agentID ID, now time.Time) RemEnvAllowance {
	ag := s.agent(agentID)
	if ag == nil {
		return RemEnvAllowance{Limitless: true}
	}
	if ag.Hold.Holds() {
		return RemEnvAllowance{Held: true, Sentence: ag.Hold.Sentence(), Ended: ag.Hold.EndSentence()}
	}
	b, used, mayUse, ok := s.BudgetUse(agentID, now)
	if !ok {
		return RemEnvAllowance{Limitless: true}
	}
	_, lim, account, measured := s.budgetUsed(ag, b, now)
	if !measured {
		return RemEnvAllowance{Limitless: true}
	}
	perPercent, known := s.UsageRate(account, lim.Key())
	if !known {
		return RemEnvAllowance{Limitless: true}
	}
	of := weekWords(lim.Key())
	if b.Period == BudgetInTotal {
		of = "a week in total"
	}
	return RemEnvAllowance{Left: (mayUse - used) * perPercent,
		AtLimit: fmt.Sprintf("bento: held at its budget, %d%% of %s. Allow more in bento.", b.Percent, of)}
}
