package core

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

func (s *State) Waits(ag *Agent) bool { return s.WaitKindOf(ag) != WaitNone }

func (s *State) WaitKindOf(ag *Agent) WaitKind { return s.waitKindIn(ag, cardCallers{}) }

func (s *State) waitKindIn(ag *Agent, cards cardCallers) WaitKind {
	if k := s.ownWaitKindIn(ag, cards); k != WaitNone {
		return k
	}
	if s.prWaitsOn(ag) {
		return WaitPR
	}
	return WaitNone
}

func (s *State) ownWaitKind(ag *Agent) WaitKind { return s.ownWaitKindIn(ag, cardCallers{}) }

func (s *State) ownWaitKindIn(ag *Agent, cards cardCallers) WaitKind {
	switch {
	case ag.StartHeld:
		return WaitStart
	case ag.Held() && ag.Waiting.Kind != WaitNone:
		return ag.Waiting.Kind
	case ag.Prompting:
		return WaitQuestion
	case ag.Status == Blocked:
		return WaitPermission
	case len(s.MCPAsksOf(ag.PaneID)) > 0:
		return WaitPermission
	case s.waitsForSignIn(ag.PaneID):
		return WaitSignIn
	case s.startWaitsForSignIn(ag.PaneID):
		return WaitSignIn
	case s.refusedSignIn(ag):
		return WaitSignIn
	case s.waitsForRead(ag.PaneID):
		return WaitRead
	case s.holdAsks(ag):
		return WaitHold
	case cards.waits(s, ag):
		return WaitCard
	case s.waitsOnScript(ag.PaneID):
		return WaitStart
	}
	return WaitNone
}

func (s *State) waitsOnScript(pane ID) bool {
	_, ok := s.ScriptHolding(pane)
	return ok
}

func (s *State) signInOf(caller ID) (MCPSignIn, bool) {
	for _, w := range s.MCP.SignIns {
		if w.Caller == caller {
			return w, true
		}
	}
	for _, b := range s.MCP.Browsers {
		if b.Caller == caller && b.Phase != BrowserTimedOut {
			return MCPSignIn{Caller: caller, Server: b.Host, URL: b.URL, At: b.At}, true
		}
	}
	return MCPSignIn{}, false
}

func (s *State) startWaitsForSignIn(pane ID) bool {
	_, ok := s.SignInWaitOf(pane)
	return ok
}

func (s *State) waitsForSignIn(caller ID) bool {
	_, ok := s.signInOf(caller)
	return ok
}

func (s *State) readOf(caller ID) (GitHubRead, bool) {
	for _, r := range s.MCP.GitHubReads {
		if r.Caller == caller {
			return r, true
		}
	}
	return GitHubRead{}, false
}

func (s *State) waitsForRead(caller ID) bool {
	_, ok := s.readOf(caller)
	return ok
}

func (s *State) WaitingFor(ag *Agent) Waiting {
	w := s.waitingFor(ag)
	if w.Kind != WaitNone {
		var card *ApprovalCard
		if w.Kind == WaitCard {
			card, _ = s.waitingCardOf(ag)
		}
		w.Wider = s.waitWidens(ag, w.Kind, card)
	}
	return w
}

func (s *State) waitingFor(ag *Agent) Waiting {
	kind := s.WaitKindOf(ag)
	switch kind {
	case WaitNone:
		return Waiting{}
	case WaitCard:
		if c, ok := s.waitingCardOf(ag); ok {
			_, hand := c.HandRows()
			return Waiting{Kind: WaitCard, Detail: c.Summary(), Ship: c.IsShip(), Commit: c.CommitsOnly(), Hand: hand}
		}
	case WaitSignIn:
		if w, ok := s.signInOf(ag.PaneID); ok {
			return Waiting{Kind: WaitSignIn, Detail: w.Server}
		}
		if v, ok := s.RefusedTurn(ag); ok {
			return Waiting{Kind: WaitSignIn, Detail: strings.TrimSuffix(v.Says, ".")}
		}
		w, _ := s.SignInWaitOf(ag.PaneID)
		return Waiting{Kind: WaitSignIn, Detail: s.SignInWho(w.Account) + " " + s.SignInPlaceWords(w.Place)}
	case WaitRead:
		r, _ := s.readOf(ag.PaneID)
		return Waiting{Kind: WaitRead, Detail: r.Object()}
	case WaitHold:
		return s.holdWaiting(ag)
	case WaitPR:
		n, _ := s.PRNeedOf(ag.WorktreeID)
		return Waiting{Kind: WaitPR, Detail: n.Words(), PRWords: n.PRWords}
	case WaitPermission:
	case WaitStart:
		if ask, ok := s.ScriptHolding(ag.PaneID); ok && !ag.StartHeld {
			return Waiting{Kind: WaitStart, Detail: "whether " + ask.Script.Name + "'s key script runs"}
		}
		if _, _, p, ok := s.Pane(ag.PaneID); ok && p.HeldIn != "" {
			return Waiting{Kind: WaitStart, Detail: "its command " + p.HeldIn}
		}
		return Waiting{Kind: WaitStart, Detail: "its command on your Mac"}
	}
	return Waiting{Kind: kind, Detail: ag.Waiting.Detail}
}

func (s *State) hasWaitingCard(caller ID) bool {
	for i := range s.Approvals {
		if c := &s.Approvals[i]; c.Caller == caller && c.Open() && !s.CardPreparing(*c) {
			return true
		}
	}
	return false
}

func (s *State) waitsOnCard(ag *Agent) bool {
	_, ok := s.waitingCardOf(ag)
	return ok
}

type cardCallers struct {
	known bool
	by    []cardCaller
}

type cardCaller struct {
	caller ID
	at     int
}

func (s *State) openCards(buf []cardCaller) cardCallers {
	by := buf[:0]
	for i := range s.Approvals {
		if c := &s.Approvals[i]; c.Open() && !c.WaitsForCaller() {
			by = append(by, cardCaller{caller: c.Caller, at: i})
		}
	}
	slices.SortFunc(by, func(a, b cardCaller) int { return cmp.Compare(a.caller, b.caller) })
	return cardCallers{known: true, by: by}
}

func (cards cardCallers) waits(s *State, ag *Agent) bool {
	if !cards.known {
		return s.waitsOnCard(ag)
	}
	i, ok := slices.BinarySearchFunc(cards.by, ag.PaneID, func(c cardCaller, id ID) int { return cmp.Compare(c.caller, id) })
	switch {
	case !ok:
		return false
	case i+1 < len(cards.by) && cards.by[i+1].caller == ag.PaneID:
		return s.waitsOnCard(ag)
	}
	return !s.cardPreparing(&s.Approvals[cards.by[i].at], ag)
}

func (s *State) waitingCardOf(ag *Agent) (*ApprovalCard, bool) {
	for i := len(s.Approvals) - 1; i >= 0; i-- {
		if c := &s.Approvals[i]; c.Caller == ag.PaneID && c.Open() && !s.cardPreparing(c, ag) && !c.WaitsForCaller() {
			return c, true
		}
	}
	return nil, false
}

func (s *State) CardPreparing(c ApprovalCard) bool {
	return s.cardPreparing(&c, s.agentByPane(c.Caller))
}

func (s *State) CardWaits(c ApprovalCard) bool {
	return c.Open() && !s.CardPreparing(c)
}

func (s *State) cardPreparing(c *ApprovalCard, ag *Agent) bool {
	if !c.Open() || c.MCP || c.Waiting || c.Away {
		return false
	}
	if c.Caller == CallerConcierge {
		return s.Concierge.Working
	}
	return ag != nil && ag.Status == Working
}

func (s *State) AgentStatus(ag *Agent) Status {
	if s.Waits(ag) {
		return Blocked
	}
	if _, _, ok := s.TaskStopped(ag); ok || s.TaskHeld(ag) {
		return Blocked
	}
	if _, ok := s.KeptNeedsUser(ag); ok {
		return Blocked
	}
	if _, ok := s.RefusedTurn(ag); ok {
		return Blocked
	}
	return ag.Status
}

func (s *State) waitingSince(ag *Agent) time.Time {
	if ag.Status == Blocked {
		return ag.LastEventAt
	}
	if s.refusedSignIn(ag) {
		return ag.Refused.At
	}
	if w, ok := s.signInOf(ag.PaneID); ok && !w.At.IsZero() {
		return w.At
	}
	if r, ok := s.readOf(ag.PaneID); ok && !r.At.IsZero() {
		return r.At
	}
	if s.holdAsks(ag) {
		return ag.Hold.Since
	}
	if c, ok := s.waitingCardOf(ag); ok {
		if !c.WaitingSince.IsZero() {
			return c.WaitingSince
		}
		if !c.Created.IsZero() {
			return c.Created
		}
	}
	if ag.Prompting && !ag.ActivityAt.IsZero() {
		return ag.ActivityAt
	}
	return ag.OrderAt()
}

func (s *State) WaitingCount() int {
	_, waiting := s.NeedsYouCount()
	return waiting
}

type Need struct {
	AgentID    ID
	WorktreeID ID
	CardID     ID
	Waits      bool
	For        WaitKind
	Status     Status
	Since      time.Time
}

func (s *State) needsIn(ag *Agent, cards cardCallers) (since time.Time, kind WaitKind, waits, ok bool) {
	if kind := s.waitKindIn(ag, cards); kind != WaitNone {
		if kind == WaitHold && !s.holdRepresents(ag) {
			return time.Time{}, WaitNone, false, false
		}
		return s.waitingSince(ag), kind, true, true
	}
	if _, since, ok := s.TaskStopped(ag); ok {
		return since, WaitNone, true, true
	}
	if s.TaskHeld(ag) {
		return ag.HeldFrom(), WaitNone, true, true
	}
	if since, ok := s.KeptNeedsUser(ag); ok {
		return since, WaitNone, true, true
	}
	if _, ok := s.RefusedTurn(ag); ok {
		return ag.Refused.At, WaitNone, true, true
	}
	switch {
	case ag.Status == Interrupted && (s.paneEngineWaits(ag.PaneID) || ag.CutByEngine != "" && ag.Resuming):
		return time.Time{}, WaitNone, false, false
	case ag.Status == Interrupted && s.remindsOf(RemindInterrupted, ag.ID):
		return time.Time{}, WaitNone, false, false
	case ag.TurnStopped && ag.Status != Interrupted:
		return time.Time{}, WaitNone, false, false
	case ag.Status == Done && ag.Verdict == VerdictAsks:
		return ag.LastEventAt, WaitQuestion, true, true
	case ag.Status == Done && ag.Verdict == VerdictFailed:
		return ag.LastEventAt, WaitNone, true, true
	case ag.Status == Done || ag.Status == Interrupted:
		return ag.LastEventAt, WaitNone, false, true
	}
	return time.Time{}, WaitNone, false, false
}

func needsBefore(aWaits, bWaits bool, aSince, bSince time.Time) int {
	if aWaits != bWaits {
		if aWaits {
			return -1
		}
		return 1
	}
	return aSince.Compare(bSince)
}

func (s *State) NeedsYou() []Need {
	var out []Need
	var buf [128]cardCaller
	cards := s.openCards(buf[:])
	for i := range s.Agents {
		ag := &s.Agents[i]
		since, kind, waits, ok := s.needsIn(ag, cards)
		if !ok {
			continue
		}
		n := Need{AgentID: ag.ID, Waits: waits, For: kind, Status: ag.Status, Since: since}
		if kind == WaitCard {
			if c, ok := s.waitingCardOf(ag); ok {
				n.CardID = c.ID
			}
		}
		out = append(out, n)
	}
	if c, ok := s.openCardOf(CallerConcierge); ok {
		out = append(out, Need{CardID: c.ID, Waits: true, For: WaitCard, Since: c.Created})
	} else if r, ok := s.readOf(CallerConcierge); ok {
		out = append(out, Need{Waits: true, For: WaitRead, Since: r.At})
	}
	for i := range s.Spaces {
		for j := range s.Spaces[i].Worktrees {
			w := &s.Spaces[i].Worktrees[j]
			if !s.prWaitsAlone(w.ID) {
				continue
			}
			n := Need{WorktreeID: w.ID, Waits: true, For: WaitPR}
			if news, ok := s.NewsOf(s.PRKeyOf(w.ID, s.PRWaits[w.ID].Number)); ok {
				n.Since = news.From
			}
			out = append(out, n)
		}
	}
	slices.SortStableFunc(out, func(a, b Need) int { return needsBefore(a.Waits, b.Waits, a.Since, b.Since) })
	return out
}

func (s *State) NeedsYouCount() (n, waiting int) {
	var buf [128]cardCaller
	cards := s.openCards(buf[:])
	for i := range s.Agents {
		if _, _, waits, ok := s.needsIn(&s.Agents[i], cards); ok {
			n++
			if waits {
				waiting++
			}
		}
	}
	if s.hasWaitingCard(CallerConcierge) || s.waitsForRead(CallerConcierge) {
		n, waiting = n+1, waiting+1
	}
	for wt := range s.PRWaits {
		if s.prWaitsAlone(wt) {
			n, waiting = n+1, waiting+1
		}
	}
	return n, waiting
}

func (s *State) prWaitsAlone(wt ID) bool {
	if _, ok := s.PRNeedOf(wt); !ok {
		return false
	}
	_, w := s.worktree(wt)
	if w == nil {
		return false
	}
	for i := range w.Tabs {
		tab := &w.Tabs[i]
		for i := range tab.Panes {
			p := &tab.Panes[i]
			if p.Kind == PaneAgent && s.agentByPane(p.ID) != nil {
				return false
			}
		}
	}
	return true
}

func (s *State) openCardOf(caller ID) (*ApprovalCard, bool) {
	for i := len(s.Approvals) - 1; i >= 0; i-- {
		if c := &s.Approvals[i]; c.Caller == caller && c.Open() && !s.CardPreparing(*c) {
			return c, true
		}
	}
	return nil, false
}

func (s *State) worstOf(match func(*Agent) bool) Status {
	worst := Idle
	for i := range s.Agents {
		if ag := &s.Agents[i]; match(ag) {
			worst = Worst(worst, s.AgentStatus(ag))
		}
	}
	return worst
}
