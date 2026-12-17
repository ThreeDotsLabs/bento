package core

import "slices"

func MoveNowHeldWords(place string) string {
	return "once its worktree on " + place + " is ready"
}

func MoveNowHeldFoot(agent, place string) string {
	return agent + " works on until its worktree on " + place + " is ready, then its turn stops."
}

type MoveTargetReady struct {
	PaneID ID
	Step   string
}

func (MoveTargetReady) isCommand() {}

func (s *State) moveNowHeld(p *Pane) bool {
	if p == nil {
		return false
	}
	pc := p.ContinueNext
	if pc == nil {
		return p.MoveBegun != nil && p.MoveBegun.Moves
	}
	if !pc.Moves || pc.Starting {
		return false
	}
	if pc.Along != "" && pc.Along != p.ID {
		return s.moveNowHeld(s.pane(pc.Along))
	}
	return pc.Readying
}

func (a *applier) moveTargetReady(c MoveTargetReady) error {
	p := a.s.pane(c.PaneID)
	if p == nil {
		return NotFoundError{"pane", c.PaneID}
	}
	pc := p.ContinueNext
	if pc == nil || !pc.Moves || pc.Starting {
		return nil
	}
	next := pc.clone()
	next.Readying = false
	if i := slices.IndexFunc(next.Steps, func(s StartStep) bool { return s.Name == c.Step }); c.Step != "" && i >= 0 && next.Steps[i].State == StepNow {
		st := &next.Steps[i]
		st.State, st.Took, st.Detail, st.Waits, st.Sent, st.Size = StepDone, a.now.Sub(st.Began), "", nil, 0, 0
	}
	p.ContinueNext = &next
	a.emit(PaneChanged{p.ID})
	a.continueMayGo(p)
	for _, ag := range a.s.Agents {
		if q := a.s.pane(ag.PaneID); q != nil && q.ID != p.ID && q.ContinueNext != nil && q.ContinueNext.Along == p.ID {
			a.continueMayGo(q)
		}
	}
	if p.ContinueNext != nil && p.ContinueNext.Now && !p.ContinueNext.Starting && a.s.carriedHolds(p.ContinueNext) {
		a.emit(MoveInterruptAsked{Panes: a.s.carriedPanes(p.ContinueNext.From, a.s.moveTo(p.ContinueNext), true)})
	}
	return nil
}

func (s *State) MoveToOf(pc PendingContinue) ID { return s.moveTo(&pc) }
