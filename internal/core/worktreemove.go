package core

import (
	"cmp"
	"slices"
)

type WorktreeMove struct {
	ID          ID            `json:"id,omitempty"`
	WorktreeID  ID            `json:"worktree"`
	Name        string        `json:"name,omitempty"`
	Target      ID            `json:"target,omitempty"`
	RemEnv      ID            `json:"remEnv,omitempty"`
	From        ID            `json:"from,omitempty"`
	Branch      string        `json:"branch,omitempty"`
	Phase       MovePhase     `json:"phase,omitempty"`
	RemoveThere bool          `json:"removeThere,omitempty"`
	Ignored     []string      `json:"ignored,omitempty"`
	Replace     bool          `json:"replace,omitempty"`
	OwnBranch   *bool         `json:"ownBranch,omitempty"`
	Without     string        `json:"without,omitempty"`
	Restart     []MoveRestart `json:"restart,omitempty"`
	Copied      []string      `json:"copied,omitempty"`
	Differ      []string      `json:"differ,omitempty"`
	Keys        []string      `json:"keys,omitempty"`
	Agent       *AgentMove    `json:"agent,omitempty"`
	Finishing   bool          `json:"-"`
	Running     bool          `json:"-"`
}

func (m WorktreeMove) InFlight() bool { return m.Running || m.Finishing }

func (m WorktreeMove) Left() bool { return !m.InFlight() && m.Phase.Left() }

func (s *State) MoveRecordLeftWords(m WorktreeMove) string {
	return MoveLeftWords(m.Name, s.placeName(m.RemEnv))
}

type AgentMove struct {
	Pane     ID              `json:"pane"`
	Tab      ID              `json:"tab,omitempty"`
	Name     string          `json:"name,omitempty"`
	Continue PendingContinue `json:"continue"`
	Begun    bool            `json:"begun,omitempty"`
	Stop     *MoveStop       `json:"stop,omitempty"`
	StopLeft *StopLeft       `json:"-"`
	Now, Cut bool            `json:"-"`
	Was      *Pane           `json:"-"`
	WasAgent *Agent          `json:"-"`
}

func (m *AgentMove) held() Pane {
	p := Pane{ID: m.Pane, Kind: PaneAgent, MoveStop: m.Stop, StopLeft: m.StopLeft, MoveNow: m.Now, MoveCut: m.Cut}
	if m.Was != nil {
		p = *m.Was
		p.MoveStop, p.StopLeft, p.MoveNow, p.MoveCut = m.Stop, m.StopLeft, m.Now, m.Cut
	}
	pc := m.Continue.clone()
	p.ContinueNext, p.MoveBegun = &pc, nil
	if m.Begun {
		p.ContinueNext, p.MoveBegun = nil, &pc
	}
	return p
}

func (m *WorktreeMove) hold(p *Pane) {
	switch {
	case p.ContinueNext != nil:
		m.Agent.Continue, m.Agent.Begun = p.ContinueNext.clone(), false
	case p.MoveBegun != nil:
		m.Agent.Continue, m.Agent.Begun = p.MoveBegun.clone(), true
	}
	m.Agent.Stop, m.Agent.StopLeft, m.Agent.Now, m.Agent.Cut = p.MoveStop, p.StopLeft, p.MoveNow, p.MoveCut
	c := m.Agent.Continue
	m.Phase, m.Running, m.Finishing = c.Phase, c.Running, c.Finishing
	m.Copied, m.Differ, m.Keys = slices.Clone(c.Copied), slices.Clone(c.Differ), slices.Clone(c.Keys)
	if m.Target == "" {
		m.Target = c.WorktreeID
	}
}

func (a *applier) onHeld(m *WorktreeMove, rule func(p *Pane)) {
	p := m.Agent.held()
	rule(&p)
	m.hold(&p)
}

func (a *applier) moveByID(id ID) (*Pane, *WorktreeMove) {
	if id == "" {
		return nil, nil
	}
	for i := range a.s.Spaces {
		for j := range a.s.Spaces[i].Worktrees {
			for k := range a.s.Spaces[i].Worktrees[j].Tabs {
				panes := a.s.Spaces[i].Worktrees[j].Tabs[k].Panes
				for n := range panes {
					p := &panes[n]
					if p.ContinueNext != nil && p.ContinueNext.ID == id || p.MoveBegun != nil && p.MoveBegun.ID == id {
						return p, nil
					}
				}
			}
		}
	}
	return nil, a.worktreeMove(slices.IndexFunc(a.s.WorktreeMoves, func(m WorktreeMove) bool { return m.ID == id }))
}

type ClosedStop struct {
	Pane ID
	Stop StopLeft
}

type AgentMoveEnded struct {
	PaneID  ID
	Settled bool
}

func (AgentMoveEnded) isCommand() {}

func (a *applier) agentMove(pane ID) *WorktreeMove {
	if pane == "" {
		return nil
	}
	return a.worktreeMove(slices.IndexFunc(a.s.WorktreeMoves, func(m WorktreeMove) bool { return m.Agent != nil && m.Agent.Pane == pane }))
}

func (s *State) AgentMoveOf(pane ID) (WorktreeMove, bool) {
	i := slices.IndexFunc(s.WorktreeMoves, func(m WorktreeMove) bool { return m.Agent != nil && m.Agent.Pane == pane })
	if i < 0 {
		return WorktreeMove{}, false
	}
	return s.WorktreeMoves[i], true
}

func (a *applier) keepClosedMove(p *Pane, tab ID) {
	pc, begun := p.ContinueNext, false
	if pc == nil && p.MoveBegun != nil && p.MoveBegun.Moves && !p.MoveBegun.Fork {
		pc, begun = p.MoveBegun, true
	}
	if pc == nil || !pc.Moves || pc.Fork {
		if p.StopLeft != nil {
			a.s.StopsClosed = append(a.s.StopsClosed, ClosedStop{Pane: p.ID, Stop: *p.StopLeft})
			p.StopLeft = nil
		}
		return
	}
	if !begun && !pc.Starting && !pc.Phase.Left() && !moveStopCurrent(p) {
		if ag := a.s.agentByPane(p.ID); ag == nil || !a.moveEndsItsProgramFirst(p, ag) {
			a.startContinue(p)
		}
		pc = p.ContinueNext
	}
	name := string(AgentClaude)
	if ag := a.s.agentByPane(p.ID); ag != nil && ag.Name != "" {
		name = ag.Name
	}
	was := *p
	was.ContinueNext, was.MoveBegun = nil, nil
	var wasAgent *Agent
	if ag := a.s.agentByPane(p.ID); ag != nil {
		c := *ag
		wasAgent = &c
	}
	m := WorktreeMove{ID: pc.ID, WorktreeID: pc.From, Target: pc.WorktreeID, Name: name, Branch: pc.Name, Phase: pc.Phase,
		RemoveThere: pc.RemoveThere, Ignored: slices.Clone(pc.Ignored), Replace: pc.Replace,
		Copied: slices.Clone(pc.Copied), Differ: slices.Clone(pc.Differ), Keys: slices.Clone(pc.Keys),
		Running: pc.Running, Finishing: pc.Finishing, Restart: slices.Clone(pc.Restart),
		Agent: &AgentMove{Pane: p.ID, Tab: tab, Name: name, Continue: pc.clone(), Begun: begun,
			Stop: p.MoveStop, StopLeft: p.StopLeft, Now: p.MoveNow, Cut: p.MoveCut, Was: &was, WasAgent: wasAgent}}
	if _, src := a.s.worktree(pc.From); src != nil {
		m.From = src.RemEnv
	}
	if _, wt := a.s.worktree(pc.WorktreeID); wt != nil {
		m.RemEnv = wt.RemEnv
	} else {
		m.RemEnv = pc.To
	}
	a.s.WorktreeMoves = append(a.s.WorktreeMoves, m)
	p.ContinueNext, p.MoveBegun, p.MoveStop, p.StopLeft, p.MoveNow, p.MoveCut = nil, nil, nil, nil, false, false
}

func (a *applier) takeBackMove(paneID ID) {
	p := a.s.pane(paneID)
	if p == nil {
		return
	}
	if i := slices.IndexFunc(a.s.StopsClosed, func(c ClosedStop) bool { return c.Pane == paneID }); i >= 0 {
		st := a.s.StopsClosed[i].Stop
		p.StopLeft = &st
		a.s.StopsClosed = slices.Delete(a.s.StopsClosed, i, i+1)
	}
	i := slices.IndexFunc(a.s.WorktreeMoves, func(m WorktreeMove) bool { return m.Agent != nil && m.Agent.Pane == paneID })
	if i < 0 {
		return
	}
	m := a.s.WorktreeMoves[i]
	held := m.Agent.held()
	p.ContinueNext, p.MoveBegun = held.ContinueNext, held.MoveBegun
	if p.ContinueNext != nil {
		p.ContinueNext.Running, p.ContinueNext.Finishing = m.Running, m.Finishing
	}
	p.MoveStop, p.StopLeft, p.MoveNow, p.MoveCut = m.Agent.Stop, m.Agent.StopLeft, m.Agent.Now, m.Agent.Cut
	a.s.WorktreeMoves = slices.Delete(a.s.WorktreeMoves, i, i+1)
	a.emit(PaneChanged{paneID})
}

func (s *State) closedMoveOf(tabID ID) *WorktreeMove {
	for i := range s.WorktreeMoves {
		if m := &s.WorktreeMoves[i]; m.Agent != nil && m.Agent.Tab == tabID {
			return m
		}
	}
	return nil
}

func (s *State) MovePane(paneID ID) (Space, Worktree, Pane, bool) {
	if sp, wt, p, ok := s.Pane(paneID); ok {
		return sp, wt, p, true
	}
	m, ok := s.AgentMoveOf(paneID)
	if !ok {
		return Space{}, Worktree{}, Pane{}, false
	}
	sp, wt := s.worktree(m.Agent.Continue.From)
	if wt == nil {
		return Space{}, Worktree{}, Pane{}, false
	}
	return *sp, *wt, m.Agent.held(), true
}

func (s *State) MoveLeftAt(wtID ID) bool {
	for _, m := range s.WorktreeMoves {
		if (m.WorktreeID == wtID || m.Target == wtID) && m.Phase.Left() {
			return true
		}
	}
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		for i := range sp.Worktrees {
			wt := &sp.Worktrees[i]
			for i := range wt.Tabs {
				tab := &wt.Tabs[i]
				for i := range tab.Panes {
					p := &tab.Panes[i]
					if c := p.ContinueNext; c != nil && c.Moves && c.Phase.Left() && (c.WorktreeID == wtID || c.From == wtID) {
						return true
					}
				}
			}
		}
	}
	return false
}

type FinishWorktreeMove struct{ WorktreeID ID }

type SetWorktreeMove struct {
	WorktreeID ID
	Now        ID
	Target     ID
	Phase      MovePhase
	Copied     []string
	Differ     []string
	Keys       []string
}

type CancelWorktreeMove struct{ WorktreeID ID }

type WorktreeMoveCancelAsked struct{ WorktreeID ID }

type WorktreeMoveCut struct{ Move WorktreeMove }

type ReopenToMove struct {
	TabID ID
	Move  MoveAgent
	From  ID
	Agent string
}

func (ReopenToMove) isCommand() {}

func (SetWorktreeMove) isCommand()       {}
func (CancelWorktreeMove) isCommand()    {}
func (FinishWorktreeMove) isCommand()    {}
func (WorktreeMoveCancelAsked) isEvent() {}
func (WorktreeMoveCut) isEvent()         {}

func (s *State) WorktreeMoveOf(wtID ID) (WorktreeMove, bool) {
	for _, m := range s.WorktreeMoves {
		if m.WorktreeID == wtID || m.Target == wtID {
			return m, true
		}
	}
	return WorktreeMove{}, false
}

func (a *applier) worktreeMove(i int) *WorktreeMove {
	if i < 0 {
		return nil
	}
	return &a.s.WorktreeMoves[i]
}

func (a *applier) applyWorktreeMove(cmd Command) error {
	switch c := cmd.(type) {
	case SetWorktreeMove:
		m := a.worktreeMove(slices.IndexFunc(a.s.WorktreeMoves, func(m WorktreeMove) bool { return m.WorktreeID == c.WorktreeID }))
		if m == nil {
			return ValidationError{"no move of that worktree runs"}
		}
		if c.Now != "" {
			m.WorktreeID = c.Now
		}
		if c.Target != "" {
			m.Target = c.Target
		}
		if c.Copied != nil {
			m.Copied = slices.Clone(c.Copied)
		}
		if c.Differ != nil {
			m.Differ = slices.Clone(c.Differ)
		}
		if c.Keys != nil {
			m.Keys = slices.Clone(c.Keys)
		}
		m.Phase = c.Phase
		return nil
	case ReopenToMove:
		return a.reopenToMove(c)
	case AgentMoveEnded:
		for _, m := range a.s.WorktreeMoves {
			if m.Agent != nil && m.Agent.Pane == c.PaneID && c.Settled {
				a.forgetRecent(func(r RecentTab) bool {
					return r.Closed && (r.TabID == m.Agent.Tab || slices.Contains(r.paneIDs(), c.PaneID))
				})
			}
		}
		a.s.WorktreeMoves = slices.DeleteFunc(a.s.WorktreeMoves, func(m WorktreeMove) bool { return m.Agent != nil && m.Agent.Pane == c.PaneID })
		return nil
	case FinishWorktreeMove:
		m, ok := a.s.WorktreeMoveOf(c.WorktreeID)
		if ok && m.Agent != nil && m.Agent.Continue.Settling {
			return a.settleCutMove(m.ID, MoveSettleForward)
		}
		switch {
		case !ok || !m.Phase.Left():
			return ValidationError{"no move of that worktree waits to be finished"}
		case m.Finishing:
			return ValidationError{"it is being finished"}
		case m.Running:
			return ValidationError{MoveLeavingWords(a.s.placeName(m.From))}
		}
		a.emit(WorktreeMoveCut{Move: m})
		return nil
	case CancelWorktreeMove:
		m, ok := a.s.WorktreeMoveOf(c.WorktreeID)
		if !ok {
			return ValidationError{"no move of that worktree runs"}
		}
		if m.Agent != nil && m.Agent.Continue.Settling {
			return a.settleCutMove(m.ID, MoveSettleUndo)
		}
		if left, ok := a.s.LeftMoveOn(m.WorktreeID); ok {
			return left.Refused(left.CancelWords())
		}
		if m.Agent != nil {
			a.emit(MoveCancelAsked{PaneID: m.Agent.Pane})
			return nil
		}
		a.emit(WorktreeMoveCancelAsked{WorktreeID: m.WorktreeID})
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) worktreeMovesRestarted() {
	kept := a.s.WorktreeMoves[:0]
	for _, m := range a.s.WorktreeMoves {
		if m.Agent != nil && m.Agent.Begun {
			continue
		}
		if m.Agent != nil {
			m.Agent.Stop = nil
		}
		if m.Agent != nil && !m.Phase.Left() && a.settles(m.Agent.Continue) {
			if m.ID == "" {
				m.ID = a.s.newID("mv")
			}
			c := &m.Agent.Continue
			c.ID, c.Settling, c.Running, c.Finishing = m.ID, true, false, true
			m.Running, m.Finishing = false, false
			kept = append(kept, m)
			a.emit(MoveSettleAsked{Move: m.ID, PaneID: m.Agent.Pane, Agent: cmpOr(m.Agent.Name, string(AgentClaude)), Continue: c.clone()})
			continue
		}
		a.emit(WorktreeMoveCut{Move: m})
		if m.Phase.Left() {
			kept = append(kept, m)
		}
	}
	a.s.WorktreeMoves = kept
}

func (a *applier) reopenToMove(c ReopenToMove) error {
	agent := cmp.Or(c.Agent, string(AgentClaude))
	to := a.s.placeName(c.Move.RemEnv)
	switch a.s.movedSince(c) {
	case movedAgent:
		return ValidationError{agent + "'s move to " + to + " ended since: it is on " + to + "."}
	case movedWorktree:
		src, _ := a.s.Worktree(c.From)
		return ValidationError{cmp.Or(c.Move.Branch, src.Branch) + " is on " + to + " already."}
	}
	if _, t := a.s.tabHome(c.TabID); t == nil {
		if i := a.s.recentIndex(c.TabID); i >= 0 && a.s.Recent[i].Closed {
			if err := a.reopenClosed(c.TabID); err != nil {
				return err
			}
		}
	}
	if _, t := a.s.tabHome(c.TabID); t != nil && len(t.Panes) > 0 {
		mv := c.Move
		mv.PaneID = t.Panes[0].ID
		return a.apply(mv)
	}
	if m, ok := a.s.WorktreeMoveOf(c.From); ok && m.Phase.Left() {
		return a.apply(FinishWorktreeMove{WorktreeID: c.From})
	}
	if _, ok := a.s.Worktree(c.From); !ok {
		return ValidationError{agent + "'s worktree is gone: there is nothing to move"}
	}
	return a.apply(MoveEmptyWorktree{WorktreeID: c.From, RemEnv: c.Move.RemEnv, Branch: c.Move.Branch, RemoveThere: c.Move.RemoveThere, Ignored: c.Move.Ignored, Replace: c.Move.Replace, Without: agent, Restart: c.Move.Restart})
}

type movedKind int

const (
	movedNot movedKind = iota
	movedAgent
	movedWorktree
)

func (s *State) movedSince(c ReopenToMove) movedKind {
	if _, t := s.tabHome(c.TabID); t != nil {
		if _, wt, _, ok := s.Pane(t.Panes[0].ID); ok && wt.RemEnv == c.Move.RemEnv {
			return movedAgent
		}
		return movedNot
	}
	if i := s.recentIndex(c.TabID); i >= 0 && s.Recent[i].Closed {
		return movedNot
	}
	src, ok := s.Worktree(c.From)
	sp, ok2 := s.SpaceOfWorktree(c.From)
	if !ok || !ok2 {
		return movedNot
	}
	hasAgent := func(id ID) bool {
		for _, ag := range s.Agents {
			if _, in, _, ok := s.Pane(ag.PaneID); ok && in.ID == id {
				return true
			}
		}
		for _, r := range s.Recent {
			if r.Closed && r.WorktreeID == id && r.Kind == PaneAgent {
				return true
			}
		}
		return false
	}
	if src.RemEnv == c.Move.RemEnv && (c.Move.Branch == "" || src.Branch == c.Move.Branch) {
		if hasAgent(src.ID) {
			return movedAgent
		}
		return movedWorktree
	}
	branch := cmp.Or(c.Move.Branch, src.Branch)
	moved := movedNot
	for i := range sp.Worktrees {
		wt := &sp.Worktrees[i]
		if wt.ID == c.From || wt.RemEnv != c.Move.RemEnv || wt.Branch != branch || wt.Gone {
			continue
		}
		if hasAgent(wt.ID) {
			return movedAgent
		}
		if _, waits := s.WorktreeMoveOf(c.From); !waits {
			moved = movedWorktree
		}
	}
	return moved
}
