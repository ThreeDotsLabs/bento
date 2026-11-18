package core

import "time"

type Uncounted struct {
	N         int       `json:"n"`
	AccountID ID        `json:"accountId,omitempty"`
	Week      time.Time `json:"week,omitzero"`
}

func (s *State) allModelsWeek(account ID) time.Time {
	for _, l := range s.AccountMeter(account).Limits {
		if l.Weekly() && l.Scope == "" {
			return l.ResetsAt
		}
	}
	return time.Time{}
}

func (s *State) noteUncounted(ag *Agent, account ID, n int) {
	week := s.allModelsWeek(account)
	u := ag.Uncounted
	if u == nil || u.AccountID != account || !sameCycle(u.Week, week) {
		u = &Uncounted{AccountID: account, Week: week}
		ag.Uncounted = u
	}
	u.N += n
}

func (s *State) AgentUncounted(agentID ID) int {
	ag := s.agent(agentID)
	if ag == nil || ag.Uncounted == nil {
		return 0
	}
	if !sameCycle(ag.Uncounted.Week, s.allModelsWeek(ag.Uncounted.AccountID)) {
		return 0
	}
	return ag.Uncounted.N
}
