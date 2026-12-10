package core

type MoveEscWatch struct{ PaneID ID }

func (MoveEscWatch) isEvent() {}

type MoveWaitPut struct{ PaneID ID }

func (MoveWaitPut) isEvent() {}

func (a *applier) moveEscHeard(ag *Agent, heard bool) (done bool) {
	p := a.s.pane(ag.PaneID)
	if p == nil || p.ContinueNext == nil || !p.ContinueNext.Moves || p.ContinueNext.Starting {
		return false
	}
	if !heard {
		if ag.InTurn() && !p.ContinueNext.EscUnheard {
			next := p.ContinueNext.clone()
			next.EscUnheard = true
			p.ContinueNext = &next
			a.emit(PaneChanged{p.ID})
			a.emit(MoveEscWatch{PaneID: p.ID})
		}
		return false
	}
	if !a.moveEscWord(ag) || ag.InTurn() {
		return false
	}
	a.continueMayGo(p)
	return true
}

func (a *applier) moveEscWord(ag *Agent) bool {
	p := a.s.pane(ag.PaneID)
	if p == nil || p.ContinueNext == nil || !p.ContinueNext.EscUnheard {
		return false
	}
	next := p.ContinueNext.clone()
	next.EscUnheard = false
	p.ContinueNext = &next
	a.emit(PaneChanged{p.ID})
	return true
}

func (a *applier) moveEscWordHeard(ag *Agent) {
	if ag.InTurn() {
		return
	}
	if p := a.s.pane(ag.PaneID); p != nil {
		a.continueMayGo(p)
	}
}

func (s *State) TurnHeld(paneID ID) bool {
	ag := s.agentByPane(paneID)
	if ag == nil {
		return false
	}
	return s.turnHeld(s.pane(paneID), ag)
}

func (s *State) turnHeld(p *Pane, ag *Agent) bool {
	return ag.InTurn() || p != nil && p.ContinueNext != nil && p.ContinueNext.Moves && p.ContinueNext.EscUnheard
}

func (s *State) LooksStopped(paneID ID) bool {
	p, ag := s.pane(paneID), s.agentByPane(paneID)
	return p != nil && ag != nil && !ag.InTurn() && s.turnHeld(p, ag) && !p.ContinueNext.Starting
}
