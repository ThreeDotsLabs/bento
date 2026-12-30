package core

import (
	"slices"
	"strings"
	"time"
)

const (
	VerdictAsks   = "asks"
	VerdictFailed = "failed"
)

type TurnKind uint8

const (
	TurnNone TurnKind = iota
	TurnAsk
	TurnResult
)

type ResultWhy uint8

const (
	ResultFinished ResultWhy = iota
	ResultStopped
	ResultCut
	ResultShell
)

type Turn struct {
	Kind    TurnKind
	For     WaitKind
	Read    bool
	Why     ResultWhy
	Verdict string
	Since   time.Time
}

func (s *State) TurnOf(ag *Agent) Turn {
	if x, ok := s.mcpAskOf(ag.PaneID); ok {
		return Turn{Kind: TurnAsk, For: WaitPermission, Since: x.At}
	}
	if kind := s.WaitKindOf(ag); kind != WaitNone {
		since := s.waitingSince(ag)
		t := Turn{Kind: TurnAsk, For: kind, Since: since}
		switch kind {
		case WaitPR:
			t.Since = s.PRWaits[ag.WorktreeID].Since
		case WaitRead:
			r, _ := s.readOf(ag.PaneID)
			t.Read, t.Since = true, r.At
		case WaitHold:
			if !s.holdRepresents(ag) {
				return Turn{}
			}
		}
		return t
	}
	if r, ok := s.mcpRequestOf(ag.PaneID); ok {
		return Turn{Kind: TurnAsk, Read: true, Since: r.At}
	}
	if _, since, ok := s.TaskStopped(ag); ok {
		return Turn{Kind: TurnAsk, Since: since}
	}
	if _, ok := s.RefusedTurn(ag); ok {
		return Turn{Kind: TurnAsk, Since: ag.Refused.At}
	}
	if s.TaskHeld(ag) {
		return Turn{Kind: TurnAsk, Since: ag.HeldFrom()}
	}
	if since, ok := s.KeptNeedsUser(ag); ok {
		return Turn{Kind: TurnAsk, Since: since}
	}
	if ag.ResultAt.IsZero() {
		return Turn{}
	}
	t := Turn{Kind: TurnResult, Since: ag.ResultAt, Verdict: ag.Verdict}
	switch {
	case ag.Status == Interrupted:
		t.Why = ResultCut
	case ag.TurnStopped:
		t.Why = ResultStopped
	case ag.Verdict == VerdictAsks || ag.Verdict == VerdictFailed:
		t.Kind = TurnAsk
	}
	return t
}

func (s *State) mcpAskOf(caller ID) (MCPAsk, bool) {
	for _, x := range s.MCP.Asks {
		if x.Caller == caller {
			return x, true
		}
	}
	return MCPAsk{}, false
}

func (s *State) mcpRequestOf(caller ID) (MCPRequest, bool) {
	for _, r := range s.MCP.Requests {
		if r.Caller == caller {
			return r, true
		}
	}
	return MCPRequest{}, false
}

type DeckCard struct {
	PaneID  ID
	AgentID ID
	Turn    Turn
}

func (c DeckCard) Asks() bool { return c.Turn.Kind == TurnAsk }

func (c DeckCard) ComesForward() bool {
	return c.Turn.Kind == TurnAsk || c.Turn.Kind == TurnResult && (c.Turn.Why == ResultFinished || c.Turn.Why == ResultShell)
}

func (c DeckCard) Shell() bool { return c.Turn.Why == ResultShell && c.AgentID == "" }

type DeckCounts struct{ Asks, Finished, Interrupted, Failed int }

func (n *DeckCounts) Count(cards []DeckCard) {
	for _, c := range cards {
		switch {
		case c.Asks():
			n.Asks++
		case c.Turn.Why == ResultCut:
			n.Interrupted++
		case c.Shell():
			n.Failed++
		default:
			n.Finished++
		}
	}
}

func (s *State) Deck() []DeckCard { return s.AppendDeck(nil) }

func (s *State) AppendDeck(out []DeckCard) []DeckCard {
	out = out[:0]
	o := &s.Overview
	for i := range s.Agents {
		ag := &s.Agents[i]
		if !o.ShowsSpace(ag.SpaceID) || slices.Contains(o.Hidden, ag.PaneID) {
			continue
		}
		if t := s.TurnOf(ag); t.Kind != TurnNone {
			out = append(out, DeckCard{PaneID: ag.PaneID, AgentID: ag.ID, Turn: t})
		}
	}
	if t, ok := s.conciergeTurn(); ok {
		out = append(out, DeckCard{PaneID: CallerConcierge, Turn: t})
	}
	out = s.appendShellCards(out)
	slices.SortStableFunc(out, func(a, b DeckCard) int {
		if a.Turn.Kind != b.Turn.Kind {
			return int(a.Turn.Kind) - int(b.Turn.Kind)
		}
		return a.Turn.Since.Compare(b.Turn.Since)
	})
	return out
}

func (s *State) appendShellCards(out []DeckCard) []DeckCard {
	o := &s.Overview
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		if !o.ShowsSpace(sp.ID) {
			continue
		}
		for j := range sp.Worktrees {
			for k := range sp.Worktrees[j].Tabs {
				panes := sp.Worktrees[j].Tabs[k].Panes
				for n := range panes {
					p := &panes[n]
					if p.Ended.Mark() && !slices.Contains(o.Hidden, p.ID) {
						out = append(out, DeckCard{PaneID: p.ID, Turn: shellTurn(p)})
					}
				}
			}
		}
	}
	return out
}

func shellTurn(p *Pane) Turn {
	return Turn{Kind: TurnResult, Why: ResultShell, Since: p.Ended.End}
}

func (s *State) conciergeTurn() (Turn, bool) {
	if c, ok := s.openCardOf(CallerConcierge); ok {
		return Turn{Kind: TurnAsk, For: WaitCard, Since: c.Created}, true
	}
	if r, ok := s.readOf(CallerConcierge); ok {
		return Turn{Kind: TurnAsk, Read: true, Since: r.At}, true
	}
	return Turn{}, false
}

func (s *State) DeckCounts() (asks, results int) {
	for _, c := range s.Deck() {
		if c.Asks() {
			asks++
		} else {
			results++
		}
	}
	return asks, results
}

type (
	DoneWith       struct{ AgentIDs []ID }
	RestoreResults struct{ Results []AgentResult }
	PRSettled      struct {
		WorktreeID ID
		At         time.Time
	}
)

type AgentResult struct {
	AgentID ID
	At      time.Time
	Status  Status
}

func (DoneWith) isCommand()       {}
func (RestoreResults) isCommand() {}
func (PRSettled) isCommand()      {}

type TurnChanged struct{ AgentID ID }

func (TurnChanged) isEvent() {}

func (s *State) ResultOf(id ID) (AgentResult, bool) {
	ag := s.agent(id)
	if ag == nil || ag.ResultAt.IsZero() {
		return AgentResult{}, false
	}
	return AgentResult{AgentID: id, At: ag.ResultAt, Status: ag.Status}, true
}

func (a *applier) applyTurn(cmd Command) error {
	switch c := cmd.(type) {
	case DoneWith:
		for _, id := range c.AgentIDs {
			if a.s.agent(id) == nil {
				return NotFoundError{"agent", id}
			}
		}
		for _, id := range c.AgentIDs {
			a.doneWith(a.s.agent(id))
		}
		return nil
	case RestoreResults:
		for _, r := range c.Results {
			ag := a.s.agent(r.AgentID)
			if ag == nil || ag.Status == Working || ag.Status == Blocked || ag.ResultAt.After(r.At) {
				continue
			}
			ag.ResultAt = r.At
			if (r.Status == Done || r.Status == Interrupted) && ag.Status == Idle {
				from := ag.Status
				ag.Status = r.Status
				a.emit(AgentStatusChanged{AgentID: ag.ID, From: from, To: r.Status})
			}
			a.emit(TurnChanged{ag.ID})
		}
		return nil
	case PRSettled:
		if _, wt := a.s.worktree(c.WorktreeID); wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		for i := range a.s.Agents {
			if ag := &a.s.Agents[i]; ag.WorktreeID == c.WorktreeID && !ag.ResultAt.IsZero() && !ag.ResultAt.After(c.At) {
				a.doneWith(ag)
			}
		}
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) doneWith(ag *Agent) {
	if ag.ResultAt.IsZero() && ag.Status != Done && ag.Status != Interrupted {
		return
	}
	ag.ResultAt = time.Time{}
	switch {
	case ag.Status == Done:
		ag.DoneAt, ag.DoneByLook = a.now, false
		a.setStatus(ag, Idle)
	case ag.Status == Interrupted && !ag.Resuming:
		a.setStatus(ag, Idle)
	}
	a.emit(TurnChanged{ag.ID})
}

func (a *applier) noteTurn(ag *Agent, to Status) {
	if to != Idle {
		ag.TaskTaken = nil
	}
	switch {
	case to == ag.Status:
	case to == Done, to == Interrupted:
		ag.ResultAt = a.now
	case to == Working, to == Blocked:
		ag.ResultAt = time.Time{}
	}
}

func (a *applier) markOldResults() {
	for i := range a.s.Agents {
		ag := &a.s.Agents[i]
		if ag.ResultAt.IsZero() && (ag.Status == Done || ag.Status == Interrupted) {
			ag.ResultAt = ag.LastEventAt
			if ag.ResultAt.IsZero() {
				ag.ResultAt = a.now
			}
		}
	}
}

const othersPromptsKept = 8

func noteOthersPrompt(ag *Agent, it OutboxItem) {
	if !it.ByOthers || it.Text == "" {
		return
	}
	ag.OthersPrompts = append(ag.OthersPrompts, strings.TrimSpace(it.Text))
	if over := len(ag.OthersPrompts) - othersPromptsKept; over > 0 {
		ag.OthersPrompts = slices.Delete(ag.OthersPrompts, 0, over)
	}
}

func takeOthersPrompt(ag *Agent, prompt string) bool {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return false
	}
	i := slices.IndexFunc(ag.OthersPrompts, func(o string) bool { return SamePrompt(o, prompt) })
	if i < 0 {
		return false
	}
	ag.OthersPrompts = slices.Delete(ag.OthersPrompts, i, i+1)
	return true
}

const promptHeardWithin = time.Minute

func heardPrompt(ag *Agent, prompt string, at time.Time) bool {
	if ag.HeardPrompt == "" || ag.HeardPrompt != strings.TrimSpace(prompt) {
		return false
	}
	d := ag.HeardPromptAt.Sub(at)
	return d > -promptHeardWithin && d < promptHeardWithin
}
