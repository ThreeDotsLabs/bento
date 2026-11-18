package core

type SendTarget struct {
	Agent    ID
	NewAgent bool
}

type PickSendTarget struct {
	WorktreeID ID
	Target     SendTarget
}

func (PickSendTarget) isCommand() {}

func (a *applier) applySendPick(cmd Command) error {
	c, ok := cmd.(PickSendTarget)
	if !ok {
		return ErrUnknownCommand
	}
	if a.s.SendPicks == nil {
		a.s.SendPicks = map[ID]SendTarget{}
	}
	a.s.SendPicks[c.WorktreeID] = c.Target
	return nil
}

func (s *State) PickedSendTarget(wt ID, exited func(Agent) bool) (SendTarget, bool) {
	pick, ok := s.SendPicks[wt]
	if !ok {
		return SendTarget{}, false
	}
	return s.ValidPick(wt, pick, exited)
}

func (s *State) ValidPick(wt ID, pick SendTarget, exited func(Agent) bool) (SendTarget, bool) {
	if pick.NewAgent {
		return pick, true
	}
	if ag, ok := s.Agent(pick.Agent); ok && ag.WorktreeID == wt && !exited(ag) {
		return pick, true
	}
	return SendTarget{}, false
}

func (s *State) NewestSendTarget(wt ID, exited func(Agent) bool) SendTarget {
	for i := len(s.Agents) - 1; i >= 0; i-- {
		if ag := s.Agents[i]; ag.WorktreeID == wt && !exited(ag) {
			return SendTarget{Agent: ag.ID}
		}
	}
	return SendTarget{NewAgent: true}
}

func (s *State) PRShipper(wt ID, number int, by ID, exited func(Agent) bool) (Agent, bool) {
	id := by
	if id == "" && number > 0 {
		for i := len(s.Approvals) - 1; i >= 0; i-- {
			if c := s.Approvals[i]; c.ShipPR() == number && c.ShipFor() == wt {
				if ag, ok := s.AgentForPane(c.Caller); ok {
					id = ag.ID
				}
				break
			}
		}
	}
	ag, ok := s.Agent(id)
	if !ok || ag.WorktreeID != wt || exited(ag) {
		return Agent{}, false
	}
	return ag, true
}

func (s *State) PRSendTarget(wt ID, number int, by ID, exited func(Agent) bool) SendTarget {
	if t, ok := s.PickedSendTarget(wt, exited); ok {
		return t
	}
	if ag, ok := s.PRShipper(wt, number, by, exited); ok {
		return SendTarget{Agent: ag.ID}
	}
	return s.NewestSendTarget(wt, exited)
}
