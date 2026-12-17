package core

import (
	"slices"
	"strings"
)

func MoveStopStep(agent string) string { return "Stop " + agent + "'s turn" }

func MoveWorktreeStep(place string) string { return "Worktree on " + place }

func MoveStopWait(agent string) string { return agent + " is stopping its turn, as Esc stops it" }

const MoveNotStoppedWords = "hasn't stopped yet"

func isMoveStopStep(s StartStep) bool {
	return strings.HasPrefix(s.Name, "Stop ") && strings.HasSuffix(s.Name, "'s turn")
}

func MoveEndStep(agent string) string { return "End " + agent + "'s program" }

func isMoveEndStep(s StartStep) bool {
	return strings.HasPrefix(s.Name, "End ") && strings.HasSuffix(s.Name, "'s program")
}

func IsMoveStopStep(name string) bool {
	s := StartStep{Name: name}
	return isMoveStopStep(s) || isMoveEndStep(s)
}

type ContinueMaking struct {
	PaneID      ID
	Detail      string
	Done, Total int
	Output      string
	Made        bool
}

func (ContinueMaking) isCommand() {}

type BeginMoveByHand struct {
	PaneID  ID
	To      ID
	Branch  string
	AskedBy string
}

func (BeginMoveByHand) isCommand() {}

type EndMoveBegun struct{ PaneID ID }

func (EndMoveBegun) isCommand() {}

func (s *State) MoveUnderway(paneID ID) (PendingContinue, bool) {
	p := s.pane(paneID)
	switch {
	case p == nil:
		return PendingContinue{}, false
	case p.MoveBegun != nil:
		return p.MoveBegun.clone(), true
	case p.ContinueNext != nil && !p.ContinueNext.Fork:
		return p.ContinueNext.clone(), true
	}
	return PendingContinue{}, false
}

func (s *State) MoveOnToast(paneID ID) bool {
	p := s.pane(paneID)
	if p == nil {
		return false
	}
	if pc := p.MoveBegun; pc != nil {
		ag := s.agentByPane(paneID)
		return pc.Now || ag == nil || !ag.InTurn()
	}
	pc := p.ContinueNext
	switch {
	case pc == nil || pc.Fork:
		return false
	case s.moveLeftRefuses(paneID) != "":
		return false
	case pc.Starting:
		return true
	case pc.Moves && pc.Along == "" && moveStopCurrent(p):
		return true
	}
	return pc.Moves && pc.Now && pc.Along == ""
}

func (s *State) MoveCancels(paneID ID) bool {
	p := s.pane(paneID)
	switch {
	case p == nil:
		return false
	case p.MoveBegun != nil:
		return true
	case p.ContinueNext != nil:
		pc := p.ContinueNext
		return !pc.Starting || pc.Moves && pc.Along == "" && !pc.Phase.Left()
	}
	return false
}

func (s *State) begunCreate(p *Pane) (Notice, bool) {
	sp, _, _, ok := s.Pane(p.ID)
	if !ok || p.MoveBegun == nil {
		return Notice{}, false
	}
	return s.RunningCreate(sp.ID, p.MoveBegun.Name)
}

func (s *State) moveBegunWhy(paneID ID) string {
	if p := s.pane(paneID); p != nil && p.MoveBegun != nil {
		return OneWaitsWords(p.MoveBegun.Name)
	}
	return ""
}

func (a *applier) beginMove(p *Pane, pc PendingContinue) {
	pc.Since = a.now
	if pc.Moves && pc.ID == "" {
		pc.ID = a.s.newID("mv")
	}
	p.MoveBegun = &pc
	p.ContinueStopped = nil
	a.emit(PaneChanged{p.ID})
}

func (a *applier) moveStopBegins(p *Pane) {
	ag := a.s.agentByPane(p.ID)
	if ag == nil || !ag.InTurn() {
		return
	}
	name := cmpOr(ag.Name, string(AgentClaude))
	step := StartStep{Name: MoveStopStep(name), State: StepNow, Began: a.now,
		Waits: []StepWait{{What: MoveStopWait(name), Who: name, Since: a.now}}}
	add := func(pc *PendingContinue) *PendingContinue {
		if pc.Along != "" || slices.ContainsFunc(pc.Steps, isMoveStopStep) {
			return pc
		}
		next := pc.clone()
		next.Steps = append(next.Steps, step)
		return &next
	}
	switch {
	case p.MoveBegun != nil:
		p.MoveBegun = add(p.MoveBegun)
	case p.ContinueNext != nil && p.ContinueNext.Moves && !p.ContinueNext.Starting:
		p.ContinueNext = add(p.ContinueNext)
	default:
		return
	}
	a.emit(PaneChanged{p.ID})
}

func (a *applier) moveStopEnded(p *Pane) {
	settle := func(pc *PendingContinue, cut bool) *PendingContinue {
		i := slices.IndexFunc(pc.Steps, func(s StartStep) bool { return isMoveStopStep(s) && s.State == StepNow })
		if i < 0 {
			return pc
		}
		next := pc.clone()
		if cut || next.Cut {
			next.Steps[i].State, next.Steps[i].Took, next.Steps[i].Waits = StepDone, a.now.Sub(next.Steps[i].Began), nil
		} else {
			next.Steps = slices.Delete(next.Steps, i, i+1)
		}
		return &next
	}
	if p.MoveBegun != nil {
		p.MoveBegun = settle(p.MoveBegun, p.MoveCut)
	}
	if p.ContinueNext != nil && p.ContinueNext.Moves {
		p.ContinueNext = settle(p.ContinueNext, false)
	}
	a.moveEndBegins(p)
}

func (a *applier) moveEndBegins(p *Pane) {
	name := a.s.agentNameOfPaneOr(p.ID)
	add := func(pc *PendingContinue) *PendingContinue {
		if slices.ContainsFunc(pc.Steps, func(s StartStep) bool { return s.State == StepNow && IsMoveStopStep(s.Name) }) {
			return pc
		}
		next := pc.clone()
		next.Steps = append(next.Steps, StartStep{Name: MoveEndStep(name), State: StepNow, Began: a.now})
		return &next
	}
	switch {
	case p.MoveStop == nil:
	case p.ContinueNext != nil && p.ContinueNext.ID == p.MoveStop.Move:
		p.ContinueNext = add(p.ContinueNext)
	case p.MoveBegun != nil && p.MoveBegun.ID == p.MoveStop.Move:
		p.MoveBegun = add(p.MoveBegun)
	}
}

func (a *applier) moveEndAnswered(p *Pane) {
	if p.ContinueNext == nil {
		return
	}
	i := slices.IndexFunc(p.ContinueNext.Steps, func(s StartStep) bool { return isMoveEndStep(s) && s.State == StepNow })
	if i < 0 {
		return
	}
	next := p.ContinueNext.clone()
	if next.Unconfirmed {
		next.Steps = slices.Delete(next.Steps, i, i+1)
	} else {
		next.Steps[i].State, next.Steps[i].Took = StepDone, a.now.Sub(next.Steps[i].Began)
	}
	p.ContinueNext = &next
}

func (a *applier) begunWorktreeStep(pc *PendingContinue) string {
	return MoveWorktreeStep(a.s.placeName(pc.To))
}

func (a *applier) moveMaking(paneID ID, branch string) bool {
	p := a.s.pane(paneID)
	if p == nil || p.MoveBegun == nil || p.MoveBegun.Name != branch {
		return false
	}
	next := p.MoveBegun.clone()
	name := a.begunWorktreeStep(&next)
	if !slices.ContainsFunc(next.Steps, func(s StartStep) bool { return s.Name == name }) {
		next.Steps = append(next.Steps, StartStep{Name: name, State: StepNow, Began: a.now})
	}
	p.MoveBegun = &next
	a.emit(PaneChanged{p.ID})
	return true
}

func (a *applier) applyMoveBegun(cmd Command) error {
	switch c := cmd.(type) {
	case MoveTargetReady:
		return a.moveTargetReady(c)
	case ContinueMaking:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		if p.MoveBegun == nil {
			return nil
		}
		next := p.MoveBegun.clone()
		name := a.begunWorktreeStep(&next)
		i := slices.IndexFunc(next.Steps, func(s StartStep) bool { return s.Name == name })
		if i < 0 || next.Steps[i].State != StepNow {
			return nil
		}
		st := &next.Steps[i]
		st.Detail, st.Done, st.Total, st.Output = c.Detail, c.Done, c.Total, c.Output
		if c.Made {
			st.State, st.Took, st.Detail, st.Output, st.Done, st.Total = StepDone, a.now.Sub(st.Began), "", "", 0, 0
		}
		p.MoveBegun = &next
		a.emit(PaneChanged{p.ID})
		return nil
	case BeginMoveByHand:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		if why := a.s.moveBegunWhy(c.PaneID); why != "" {
			return ValidationError{why}
		}
		_, own, _, _ := a.s.Pane(c.PaneID)
		a.beginMove(p, PendingContinue{Name: c.Branch, To: c.To, Goes: true, Open: true, Moves: true, From: own.ID, OwnBranch: c.Branch == own.Branch, AskedBy: c.AskedBy})
		return nil
	case EndMoveBegun:
		a.endBegunRecord(c.PaneID)
		if p := a.s.pane(c.PaneID); p != nil && p.MoveBegun != nil {
			p.MoveBegun = nil
			a.emit(PaneChanged{p.ID})
		}
		return nil
	}
	return ErrUnknownCommand
}

func MoveFailedTitle(agent, to string, goes bool) string {
	if !goes {
		return "Couldn't copy " + agent + " to " + to
	}
	return "Couldn't move " + agent + " to " + to
}

func MoveCancelledTitle(agent, to string) string {
	return "Cancelled the move of " + agent + " to " + to
}

func (a *applier) endBegunRecord(paneID ID) {
	a.s.WorktreeMoves = slices.DeleteFunc(a.s.WorktreeMoves, func(m WorktreeMove) bool {
		return m.Agent != nil && m.Agent.Pane == paneID && m.Agent.Begun
	})
}
