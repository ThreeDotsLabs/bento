package core

type MarkUnread struct{ AgentID ID }

func (MarkUnread) isCommand() {}

func (a *applier) markUnread(c MarkUnread) error {
	ag := a.s.agent(c.AgentID)
	if ag == nil {
		return NotFoundError{"agent", c.AgentID}
	}
	if ag.Status != Idle {
		return nil
	}
	ag.Status = Done
	if ag.ResultAt.IsZero() {
		ag.ResultAt = ag.LastEventAt
	}
	a.emit(AgentStatusChanged{AgentID: ag.ID, From: Idle, To: Done})
	if a.isOnScreen(ag) {
		a.s.KeptUnread = ag.ID
	}
	return nil
}
