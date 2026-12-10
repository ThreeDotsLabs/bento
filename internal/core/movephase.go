package core

import (
	"fmt"
	"slices"
	"time"
)

type MovePhase string

const (
	MoveWaiting   MovePhase = ""
	MovePreparing MovePhase = "preparing"
	MoveStarted   MovePhase = "started"
	MoveLeaving   MovePhase = "leaving"
	MovePlaced    MovePhase = "placed"
	MoveSettled   MovePhase = "settled"
)

func (p MovePhase) Left() bool { return p == MoveLeaving || p == MovePlaced || p == MoveSettled }

type SetMovePhase struct {
	PaneID ID
	Move   ID
	Phase  MovePhase
	Copied []string
	Differ []string
	Keys   []string
	Head   string
}

type MarkMadeFor struct {
	WorktreeID ID
	Mark       *MadeForMove
}

type MoveWrote struct {
	Path    string `json:"path"`
	Sum     string `json:"sum"`
	Tracked bool   `json:"tracked,omitempty"`
	Written bool   `json:"written,omitempty"`
	Found   bool   `json:"found,omitempty"`
}

type SetMoveWrote struct {
	WorktreeID ID
	Wrote      []MoveWrote
	Move       ID
}

type WorktreeMarked struct{ ID ID }

type FinishLeftMove struct{ PaneID ID }

type SettleCutMove struct {
	Move ID
	Way  MoveSettleWay
}

type MoveSettleWay string

const (
	MoveSettleAsk     MoveSettleWay = ""
	MoveSettleForward MoveSettleWay = "forward"
	MoveSettleUndo    MoveSettleWay = "undo"
)

type MoveSettleAsked struct {
	Move     ID
	PaneID   ID
	Agent    string
	Continue PendingContinue
	Way      MoveSettleWay
}

type SetMoveSettled struct {
	Move    ID
	Forward bool
	Undo    bool
}

type MoveCutCounted struct{ Move ID }

type SetMoveFinishing struct {
	PaneID     ID
	WorktreeID ID
	On         bool
}

type MoveCancelAsked struct{ PaneID ID }

func (a *applier) settlingOf(id ID) (pc *PendingContinue, src ID, name string, p *Pane, rec *WorktreeMove) {
	p, rec = a.moveByID(id)
	switch {
	case p != nil && p.ContinueNext != nil && p.ContinueNext.ID == id && p.ContinueNext.Settling:
		name = string(AgentClaude)
		if ag := a.s.agentByPane(p.ID); ag != nil {
			name = cmpOr(ag.Name, name)
		}
		return p.ContinueNext, p.ID, name, p, nil
	case rec != nil && rec.Agent != nil && rec.Agent.Continue.Settling:
		return &rec.Agent.Continue, rec.Agent.Pane, cmpOr(rec.Agent.Name, string(AgentClaude)), nil, rec
	}
	return nil, "", "", nil, nil
}

func (a *applier) settleCutMove(id ID, way MoveSettleWay) error {
	pc, src, name, p, _ := a.settlingOf(id)
	if pc == nil {
		return ValidationError{"no cut move waits to be settled"}
	}
	if pc.Finishing {
		return ValidationError{"bento is reading where it went now"}
	}
	if p != nil {
		next := pc.clone()
		next.Finishing = true
		p.ContinueNext = &next
		pc = p.ContinueNext
		a.emit(PaneChanged{p.ID})
	} else {
		pc.Finishing = true
	}
	a.emit(MoveSettleAsked{Move: id, PaneID: src, Agent: name, Continue: pc.clone(), Way: way})
	return nil
}

func (a *applier) setMoveSettled(c SetMoveSettled) error {
	pc, _, _, p, _ := a.settlingOf(c.Move)
	if pc == nil {
		return ValidationError{"no cut move waits to be settled"}
	}
	next := pc.clone()
	next.Finishing = false
	if c.Forward {
		next.Settling, next.Phase = false, MoveLeaving
	}
	if p != nil {
		p.ContinueNext = &next
		if c.Undo {
			p.ContinueNext = nil
		}
		a.emit(PaneChanged{p.ID})
		return nil
	}
	if c.Undo {
		a.s.WorktreeMoves = slices.DeleteFunc(a.s.WorktreeMoves, func(m WorktreeMove) bool { return m.ID == c.Move })
		return nil
	}
	*pc = next
	_, rec := a.moveByID(c.Move)
	rec.Phase = next.Phase
	return nil
}

func (s *State) moveFrom(pc PendingContinue) string {
	if _, src := s.worktree(pc.From); src != nil {
		return s.placeName(src.RemEnv)
	}
	return ThisMac
}

func MoveLeavingWords(from string) string {
	return "Its files are leaving " + from + ": it can't be stopped now."
}

func MoveUnsavedWords(why, name, from string) string {
	return "bento couldn't write its record of the move on This Mac (" + why + "), so it didn't start. " + name + " stays on " + from + " as it was."
}

func MoveUnsavedStuckWords(why, name, from, to string) string {
	return "bento couldn't write its record of this move (" + why + ") and stopped touching it. " + name + "'s files are on " + from + ", on " + to +
		" or both; nothing is deleted. Quit bento and open it again: it reads both and finishes or undoes the move."
}

func WaitClockOf(d time.Duration) string { return waitClock(d) }

func (s *State) MoveLeft(paneID ID) (to, from string, ok bool) {
	p := s.pane(paneID)
	if p == nil || p.ContinueNext == nil {
		return "", "", false
	}
	pc := p.ContinueNext
	if !pc.Moves || !pc.Phase.Left() || pc.Running || pc.Finishing {
		return "", "", false
	}
	to = s.placeName(pc.To)
	if _, wt := s.worktree(pc.WorktreeID); wt != nil {
		to = s.placeName(wt.RemEnv)
	}
	return to, s.moveFrom(*pc), true
}

func MoveLeftWords(agent, to string) string {
	return "bento quit while " + agent + " moved to " + to
}

func MoveLeftNote(agent, to, from string) string {
	return agent + "'s files are on " + to + "; nothing on " + from + " is removed until the move is finished"
}

func (s *State) moveLeftRefuses(paneID ID) string {
	to, _, ok := s.MoveLeft(paneID)
	if !ok {
		return ""
	}
	return "finish its move to " + to + " first: Finish the Move on its tab's bar"
}

func (s *State) MoveFrom(pc PendingContinue) string { return s.moveFrom(pc) }

func (SetMovePhase) isCommand()     {}
func (FinishLeftMove) isCommand()   {}
func (SettleCutMove) isCommand()    {}
func (SetMoveSettled) isCommand()   {}
func (MoveCutCounted) isCommand()   {}
func (MoveSettleAsked) isEvent()    {}
func (MarkMadeFor) isCommand()      {}
func (SetMoveWrote) isCommand()     {}
func (SetMoveFinishing) isCommand() {}
func (WorktreeMarked) isEvent()     {}
func (MoveCancelAsked) isEvent()    {}

func (a *applier) applyMovePhase(cmd Command) error {
	switch c := cmd.(type) {
	case SettleCutMove:
		return a.settleCutMove(c.Move, c.Way)
	case SetMoveSettled:
		return a.setMoveSettled(c)
	case MoveCutCounted:
		p, rec := a.moveByID(c.Move)
		switch {
		case p != nil && p.ContinueNext != nil && p.ContinueNext.ID == c.Move:
			next := p.ContinueNext.clone()
			next.CutCounted = true
			p.ContinueNext = &next
			a.emit(PaneChanged{p.ID})
		case rec != nil && rec.Agent != nil:
			rec.Agent.Continue.CutCounted = true
		default:
			return NotFoundError{"move", c.Move}
		}
		return nil
	case FinishLeftMove:
		if p := a.s.pane(c.PaneID); p != nil && p.ContinueNext != nil && p.ContinueNext.Settling {
			return a.settleCutMove(p.ContinueNext.ID, MoveSettleForward)
		}
		if m := a.agentMove(c.PaneID); m != nil && m.Agent.Continue.Settling {
			return a.settleCutMove(m.ID, MoveSettleForward)
		}
		p := a.s.pane(c.PaneID)
		if p == nil {
			if m := a.agentMove(c.PaneID); m != nil {
				return a.applyWorktreeMove(FinishWorktreeMove{WorktreeID: m.WorktreeID})
			}
			return NotFoundError{"pane", c.PaneID}
		}
		if p.ContinueNext == nil || !p.ContinueNext.Moves || !p.ContinueNext.Phase.Left() {
			return ValidationError{"no move of this tab waits to be finished"}
		}
		if p.ContinueNext.Finishing {
			return ValidationError{"it is being finished"}
		}
		if p.ContinueNext.Running {
			return ValidationError{"its move runs now: it finishes by itself"}
		}
		name := string(AgentClaude)
		if ag := a.s.agentByPane(p.ID); ag != nil {
			name = cmpOr(ag.Name, name)
		}
		a.emit(ContinueDidntRun{PaneID: p.ID, Agent: name, Continue: p.ContinueNext.clone()})
		return nil
	case SetMoveFinishing:
		if m := a.agentMove(c.PaneID); m != nil {
			m.Finishing = c.On
			m.Running = false
		}
		if p := a.s.pane(c.PaneID); p != nil && p.ContinueNext != nil {
			pc := p.ContinueNext.clone()
			pc.Finishing, pc.Running = c.On, false
			p.ContinueNext = &pc
		}
		if m := a.worktreeMove(slices.IndexFunc(a.s.WorktreeMoves, func(m WorktreeMove) bool { return m.WorktreeID == c.WorktreeID })); m != nil && c.WorktreeID != "" {
			m.Finishing = c.On
			if c.On {
				m.Running = false
			}
		}
		return nil
	case SetMovePhase:
		var p *Pane
		var rec *WorktreeMove
		switch {
		case c.Move != "":
			if p, rec = a.moveByID(c.Move); p == nil && (rec == nil || rec.Agent == nil) {
				return NotFoundError{"move", c.Move}
			}
		default:
			if p = a.s.pane(c.PaneID); p == nil {
				rec = a.agentMove(c.PaneID)
			}
		}
		if p == nil {
			if m := rec; m != nil {
				m.Phase, m.Agent.Continue.Phase = c.Phase, c.Phase
				if c.Copied != nil {
					m.Copied, m.Agent.Continue.Copied = slices.Clone(c.Copied), slices.Clone(c.Copied)
				}
				if c.Differ != nil {
					m.Differ, m.Agent.Continue.Differ = slices.Clone(c.Differ), slices.Clone(c.Differ)
				}
				if c.Keys != nil {
					m.Keys, m.Agent.Continue.Keys = slices.Clone(c.Keys), slices.Clone(c.Keys)
				}
				if c.Head != "" {
					m.Agent.Continue.Head = c.Head
				}
				if _, wt := a.s.worktree(m.Target); wt != nil && wt.Path != "" {
					m.Agent.Continue.ToPath = wt.Path
				}
				return nil
			}
			return NotFoundError{"pane", c.PaneID}
		}
		if p.ContinueNext == nil || !p.ContinueNext.Moves {
			return ValidationError{"no move runs from that tab"}
		}
		pc := p.ContinueNext.clone()
		pc.Phase = c.Phase
		if c.Copied != nil {
			pc.Copied = slices.Clone(c.Copied)
		}
		if c.Differ != nil {
			pc.Differ = slices.Clone(c.Differ)
		}
		if c.Keys != nil {
			pc.Keys = slices.Clone(c.Keys)
		}
		if c.Head != "" {
			pc.Head = c.Head
		}
		if _, wt := a.s.worktree(pc.WorktreeID); wt != nil && wt.Path != "" {
			pc.ToPath = wt.Path
		}
		p.ContinueNext = &pc
		a.emit(PaneChanged{p.ID})
		return nil
	case SetMoveWrote:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		wt.MoveWrote = slices.Clone(c.Wrote)
		wt.MoveWroteBy = c.Move
		if wt.MoveWrote == nil {
			wt.MoveWroteBy = ""
		}
		return nil
	case MarkMadeFor:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if c.Mark == nil {
			wt.MadeFor = nil
		} else {
			m := *c.Mark
			wt.MadeFor = &m
		}
		a.emit(WorktreeMarked{ID: wt.ID})
		return nil
	case KeepLeftByMove:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		of := c.Of
		wt.LeftByMove = &of
		return nil
	}
	return ErrUnknownCommand
}

func (s *State) MoveThere(space, remEnv ID, branch string) (wt Worktree, open bool, busy, holds string) {
	wt, open = s.MoveBranchOpen(space, remEnv, branch)
	if !open {
		return wt, false, "", ""
	}
	for _, ag := range s.Agents {
		if ag.WorktreeID == wt.ID {
			return wt, true, cmpOr(ag.Name, string(AgentClaude)) + " works in it", ""
		}
	}
	switch n := len(wt.Tabs); {
	case n == 1:
		holds = "1 tab is open in it"
	case n > 1:
		holds = fmt.Sprintf("%d tabs are open in it", n)
	}
	return wt, true, "", holds
}

func (s *State) MoveThereRefused(space, remEnv ID, branch string) string {
	wt, open, busy, holds := s.MoveThere(space, remEnv, branch)
	switch {
	case !open:
		return ""
	case busy != "":
		return branch + " is open in " + wt.DisplayName() + " on " + s.placeName(remEnv) + ": " + busy
	case holds != "":
		return branch + " is open in " + wt.DisplayName() + " on " + s.placeName(remEnv) + ": " + holds + "; move it on a new branch beside it, such as " + branch + "-2"
	}
	return ""
}

func (s *State) MadeForWords(wt Worktree) string {
	if wt.MadeFor == nil {
		return ""
	}
	if wt.MadeFor.Pane == "" {
		return "for this worktree's move from " + s.placeName(wt.MadeFor.From)
	}
	agent := string(AgentClaude)
	if ag := s.agentByPane(wt.MadeFor.Pane); ag != nil && ag.Name != "" {
		agent = ag.Name
	}
	return "for " + agent + "'s move from " + s.placeName(wt.MadeFor.From)
}
