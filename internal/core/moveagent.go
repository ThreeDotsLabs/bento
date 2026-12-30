package core

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

type MoveAgent struct {
	PaneID        ID
	RemEnv        ID
	AskedBy       string
	Branch        string
	RemoveThere   bool
	Ignored       []string
	WithShells    bool
	Replace       bool
	Now           bool
	EndTyped      bool
	Restart       []MoveRestart
	Remember      *IgnoredChoice
	IgnoredPicked *IgnoredMode
}

func (MoveAgent) isCommand() {}

type MoveNow struct{ PaneID ID }

func (MoveNow) isCommand() {}

type MoveNowOver struct{ PaneID ID }

func (MoveNowOver) isCommand() {}

type MoveInterruptAsked struct{ Panes []ID }

func (MoveInterruptAsked) isEvent() {}

type StopForMove struct{ PaneID ID }

func (StopForMove) isCommand() {}

type HoldMoveStop struct {
	PaneID ID
	Why    string
}

type SendMoveStop struct{ PaneID ID }

type DropMoveStop struct{ PaneID ID }

func (HoldMoveStop) isCommand() {}
func (SendMoveStop) isCommand() {}
func (DropMoveStop) isCommand() {}

type MoveStopAsked struct{ PaneID ID }

func (MoveStopAsked) isEvent() {}

type MoveOnUsersWord struct {
	PaneID ID
	Place  string
}

func (MoveOnUsersWord) isEvent() {}

type MoveEscNotSent struct {
	PaneID ID
	Why    string
}

func (MoveEscNotSent) isCommand() {}

type TryMoveLink struct{ PaneID ID }

func (TryMoveLink) isCommand() {}

type MoveLinkTryAsked struct{ PaneID ID }

func (MoveLinkTryAsked) isEvent() {}

type GoOnAfterMove struct {
	AgentID  ID
	To, From string
	Text     string
}

func (GoOnAfterMove) isCommand() {}

const MoveNowAfter = 10 * time.Second

const MoveWakeWords = "I moved you to another machine in the middle of your turn, because the user chose to move you, " +
	"and ended your program to do it. Your branch and its files came along, uncommitted ones too; " +
	"the processes you started, /tmp and your scratchpad stayed behind (my note at your session's start says where you are now). " +
	CutTurnGoOn

const CutTurnGoOn = "That is the interruption you see last: it may read as the user's, the tool call it cut as rejected or interrupted by them, " +
	"perhaps with a word to wait for them, but the user refused nothing and isn't waiting to be asked. " +
	"A command it cut stopped before it finished and its output is lost. " +
	"Run that call again, then carry on with your task as you planned it, without asking the user whether to go on."

func MoveDidntNote(to, from string) string {
	return "The move to " + to + " didn't happen: you are still on " + from + ", in the same folder, and none of your files changed."
}

func MoveDidntWakeWords(to, from string) string {
	return MoveDidntNote(to, from) + " I ended your turn for the move all the same. " + CutTurnGoOn
}

func (s *State) moveAsks(ag *Agent) WaitKind {
	if s.CallBesideAsk(ag) != "" {
		return WaitNone
	}
	return s.ownAskForMove(ag)
}

func (s *State) ownAskForMove(ag *Agent) WaitKind {
	if ag == nil || ag.Status != Blocked || ag.Waiting.Bento || ag.Waiting.Subagent || ag.Subagents > 0 || len(s.MCPAsksOf(ag.PaneID)) > 0 {
		return WaitNone
	}
	switch k := s.ownWaitKind(ag); k {
	case WaitQuestion, WaitPermission, WaitPlan:
		return k
	}
	return WaitNone
}

func MoveGitOpenWords(op, worktree string) string {
	return "a " + op + " is in progress in " + worktree + ": finish or abort it, then move"
}

func (p Pane) HasConversation() bool {
	return p.Saved || p.Fork != nil && PlainSessionID(p.Fork.Session)
}

func (s *State) MoveAsks(paneID ID) WaitKind { return s.moveAsks(s.agentByPane(paneID)) }

func MoveAskedAgain(asked WaitKind, tool string) string {
	switch asked {
	case WaitQuestion:
		return "Your question to the user wasn't answered: ask it again."
	case WaitPermission:
		if tool == "" {
			return "A tool call of yours waited for the user's permission when you were moved: it didn't run, and the user didn't answer."
		}
		return "Your " + tool + " call waited for the user's permission when you were moved: it didn't run, and the user didn't answer."
	case WaitPlan:
		return "Your plan wasn't approved yet: show it again."
	}
	return ""
}

func (s *State) MoveCard(paneID ID) (rows int, ok bool) {
	ag := s.agentByPane(paneID)
	if ag == nil {
		return 0, false
	}
	c, ok := s.waitingCardOf(ag)
	if !ok {
		return 0, false
	}
	return len(c.Items), true
}

func MoveCardRow(rows int, agent, to string) string {
	return "its card (" + itoa(rows) + " " + plural(rows, "row") + ") is withdrawn: " + agent + " stages it again on " + to
}

func MoveCardWords(rows int) string {
	return "Your card (" + itoa(rows) + " " + plural(rows, "row") + ") was withdrawn by the move: stage it again and call request_approval."
}

func MoveAskedLine(asked WaitKind, agent, to string) string {
	switch asked {
	case WaitQuestion:
		return agent + " waits for your answer: it asks again on " + to + "."
	case WaitPermission:
		return agent + " waits for your permission: it asks again on " + to + "."
	case WaitPlan:
		return agent + " waits for you to approve its plan: it shows it again on " + to + "."
	}
	return ""
}

const MoveCutWords = "Its turn was stopped for the move."

type MoveAgentRequested struct {
	PaneID      ID
	Move        ID
	RemEnv      ID
	Branch      string
	RemoveThere bool
	Ignored     []string
	WithShells  bool
	Replace     bool
	Along       []ID
	Part        string
	Now         bool
	Restart     []MoveRestart
}

func (MoveAgentRequested) isEvent() {}

func MovedPart(to, from string) string {
	return "You were moved to " + to + " from " + from + ": same branch, same files of the worktree. " +
		"Your /tmp, scratchpad and the processes you started stayed on " + from + "."
}

func MoveTitle(from Place) string {
	if from.OffersAMove() {
		return "Move to " + ThisMac + "…"
	}
	return "Move to Remote Environment…"
}

func (s *State) MovePlaces(paneID ID, now time.Time) []ID {
	sp, own, _, ok := s.Pane(paneID)
	if !ok {
		return nil
	}
	return s.movePlacesOf(sp.ID, own, now)
}

func (s *State) MoveWorktreePlaces(wtID ID, now time.Time) []ID {
	sp, wt := s.worktree(wtID)
	if wt == nil {
		return nil
	}
	return s.movePlacesOf(sp.ID, *wt, now)
}

func (s *State) MovePlacesAll(paneID ID) []ID {
	_, own, _, ok := s.Pane(paneID)
	if !ok {
		return nil
	}
	var out []ID
	for _, h := range s.placeIDs() {
		if h != own.RemEnv {
			out = append(out, h)
		}
	}
	return out
}

func (s *State) movePlacesOf(space ID, own Worktree, now time.Time) []ID {
	var out []ID
	for _, id := range s.placeIDs() {
		if id == own.RemEnv {
			continue
		}
		if h, ok := s.RemEnv(id); ok && s.RemEnvPlaceWhy(h, space, now) != "" {
			continue
		}
		out = append(out, id)
	}
	return out
}

func (s *State) MoveRefused(paneID ID, now time.Time) string {
	if why, kind := s.entryRefused(paneID, now, ""); why != "" && kind != refusesMayStillRun {
		return why
	}
	if why := s.moveRefused(paneID, now); why != "" {
		return why
	}
	for _, pane := range s.MoveAlong(paneID) {
		if why := s.moveRefused(pane, now); why != "" {
			ag, _ := s.AgentForPane(pane)
			return cmpOr(ag.Name, string(AgentClaude)) + " works in it too and can't come along: " + why
		}
	}
	return ""
}

func MoveAlongWords(agent string) string {
	return agent + ", not selected: a worktree moves whole"
}

func (s *State) MoveWorktreeRefused(wtID ID, now time.Time) string {
	_, wt := s.worktree(wtID)
	if wt == nil {
		return "the worktree is gone"
	}
	n := 0
	for _, ag := range s.MovingAgents(wtID) {
		n++
		if why := s.moveRefused(ag.PaneID, now); why != "" {
			return why
		}
	}
	if n == 0 {
		return s.moveEmptyRefused(*wt, now)
	}
	return ""
}

func (s *State) moveEmptyRefused(wt Worktree, now time.Time) string {
	sp, _ := s.worktree(wt.ID)
	switch {
	case wt.Branch == "" || wt.Branch == "HEAD":
		return wt.DisplayName() + " has no branch checked out: a move goes on on its branch"
	case len(sp.Worktrees) > 0 && sp.Worktrees[0].ID == wt.ID:
		return "the main checkout stays where it is"
	case wt.Removing:
		return "the worktree is being removed"
	case len(s.movePlacesOf(sp.ID, wt, now)) == 0:
		return "no remote environment is ready: add one in Settings › Remote Environments"
	}
	if why := s.moveBusy("", wt); why != "" {
		return why
	}
	if s.worktreeMoving(wt.ID) {
		return "a move of " + wt.DisplayName() + " is already in progress"
	}
	return ""
}

func (s *State) MoveConversationRefused(paneID, to ID) string {
	sp, own, p, ok := s.Pane(paneID)
	if !ok || !p.HasConversation() {
		return ""
	}
	from, _, kind, _ := s.ContinueEdge(paneID)
	ag, _ := s.AgentForPane(paneID)
	who := cmpOr(ag.Name, string(AgentClaude))
	switch {
	case !s.WorktreePlace(own).CopiesConversationsToThisMac() && from.On() && from.Conversations(kind) == ConversationsApart:
		return who + " runs in " + from.Type.Name() + " without a saved home, so the conversation can't come along"
	case to == "" && sp.Sandbox.On() && sp.Sandbox.Conversations(kind) == ConversationsApart:
		return "this space's " + sp.Sandbox.Type.Name() + " agents start without a saved home, so the conversation can't come along"
	}
	return ""
}

func (s *State) MoveAlong(paneID ID) []ID {
	_, own, _, ok := s.Pane(paneID)
	if !ok {
		return nil
	}
	var out []ID
	for _, ag := range s.Agents {
		if s.movingAgent(ag, own.ID) && ag.PaneID != paneID {
			out = append(out, ag.PaneID)
		}
	}
	return out
}

func (s *State) moveRefused(paneID ID, now time.Time) string {
	if why := s.moveAnywhereRefused(paneID, now); why != "" {
		return why
	}
	if len(s.MovePlaces(paneID, now)) == 0 {
		return "no remote environment is ready: add one in Settings › Remote Environments"
	}
	return ""
}

func (s *State) MoveOutRefused(paneID ID, now time.Time) string {
	if why := s.moveAnywhereRefused(paneID, now); why != "" {
		return why
	}
	for _, pane := range s.MoveAlong(paneID) {
		if why := s.moveAnywhereRefused(pane, now); why != "" {
			return why
		}
	}
	return ""
}

func (s *State) moveAnywhereRefused(paneID ID, now time.Time) string {
	if why := s.moveBegunWhy(paneID); why != "" {
		return why
	}
	if why := s.MoveWaitRefused(paneID, "", "", now); why != "" {
		return why
	}
	_, own, _, _ := s.Pane(paneID)
	if own.Branch == "" || own.Branch == "HEAD" {
		return own.DisplayName() + " has no branch checked out: a move goes on on its branch"
	}
	return s.moveBusy(paneID, own)
}

func (s *State) MoveWaitRefused(paneID, cardID, rowID ID, now time.Time) string {
	_, _, p, ok := s.Pane(paneID)
	_, found := s.AgentForPane(paneID)
	if !ok || !found || p.Kind != PaneAgent {
		return "only an agent's conversation goes on in another worktree"
	}
	if why := s.continueWaitsWhy(paneID, cardID, rowID, now); why != "" {
		return why
	}
	if !p.HasConversation() {
		return ""
	}
	switch {
	case s.ContinueCantFork(paneID) != "":
		return s.ContinueCantFork(paneID) + "; update Claude Code"
	case !PlainSessionID(p.SessionID):
		return "the session id contains unsupported characters"
	}
	return ""
}

func (s *State) worktreeMoving(wtID ID) bool {
	return slices.Contains(s.MovingWorktrees, wtID) || slices.ContainsFunc(s.WorktreeMoves, func(m WorktreeMove) bool { return m.WorktreeID == wtID })
}

func (s *State) moveBusy(paneID ID, wt Worktree) string {
	for _, c := range s.Approvals {
		if !c.Running() {
			continue
		}
		in := c.ShipFor() == wt.ID || c.WorktreeID == wt.ID
		if _, cw, _, ok := s.Pane(c.Caller); ok && cw.ID == wt.ID {
			in = true
		}
		if in {
			row, _, _, _ := c.Applying()
			return MoveStepWords(row.Kind) + " is running in " + wt.DisplayName() + "; wait for it to finish before moving"
		}
	}
	if _, ok := s.RunningPush(wt.ID); ok {
		return "a push is running in " + wt.DisplayName() + "; wait for it to finish before moving"
	}
	if _, ok := s.RunningUpdate(wt.ID); ok {
		return "an update is running in " + wt.DisplayName() + "; wait for it to finish before moving"
	}
	if _, ok := s.RunningMove(wt.ID); ok {
		return "a move of changes is running in " + wt.DisplayName() + "; wait for it to finish before moving"
	}
	if paneID != "" && s.worktreeMoving(wt.ID) {
		return "a move of " + wt.DisplayName() + " is already in progress"
	}
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		for i := range sp.Worktrees {
			other := &sp.Worktrees[i]
			for i := range other.Tabs {
				tab := &other.Tabs[i]
				for i := range tab.Panes {
					p := &tab.Panes[i]
					if p.ID != paneID && p.ContinueNext != nil && p.ContinueNext.Moves && p.ContinueNext.From == wt.ID && p.ContinueNext.Along == "" {
						return "a move of " + wt.DisplayName() + " is already in progress"
					}
					if p.ID != paneID && p.MoveBegun != nil && p.MoveBegun.Moves && p.MoveBegun.From == wt.ID {
						return "a move of " + wt.DisplayName() + " is already in progress"
					}
				}
			}
		}
	}
	return ""
}

func MoveBesideOldWorktree(branch, from string) (name, what string) {
	return "Remove " + branch + "'s worktree on " + from + " after the move",
		"kept 7 days in bento's trash on " + from + "; Undo, on the removal's balloon, and Settings › Worktrees › Removed bring it back"
}

func MoveStepWords(k ApprovalKind) string {
	switch k {
	case KindNewBranch:
		return "a new branch"
	case KindCommit:
		return "a commit"
	case KindPush:
		return "a push"
	}
	return "a card's step"
}

func (s *State) MoveBranchOpen(space ID, remEnv ID, branch string) (Worktree, bool) {
	sp, ok := s.Space(space)
	if !ok {
		return Worktree{}, false
	}
	for i := range sp.Worktrees {
		wt := &sp.Worktrees[i]
		if wt.RemEnv == remEnv && wt.Branch == branch && !wt.Gone && !wt.Removing {
			return *wt, true
		}
	}
	return Worktree{}, false
}

func (a *applier) moveAgent(c MoveAgent) error {
	why, along := a.s.MoveRefused(c.PaneID, a.now), a.s.MoveAlong(c.PaneID)
	if why != "" {
		return ValidationError{why}
	}
	sp, own, _, _ := a.s.Pane(c.PaneID)
	if c.RemEnv == own.RemEnv {
		return ValidationError{"already running on " + a.s.placeName(own.RemEnv)}
	}
	if !slices.Contains(a.s.MovePlaces(c.PaneID, a.now), c.RemEnv) {
		if h := a.s.remEnv(c.RemEnv); h == nil {
			return NotFoundError{"remote environment", c.RemEnv}
		} else if why := a.s.RemEnvPlaceWhy(*h, sp.ID, a.now); why != "" {
			return ValidationError{h.Name + " " + why}
		}
		return ValidationError{"it can't move to " + a.s.placeName(c.RemEnv)}
	}
	if why := a.s.WorktreePlace(own).KeepsOldFolderWhy(); c.RemoveThere && why != "" {
		return ValidationError{why}
	}
	branch := cmpOr(strings.TrimSpace(c.Branch), own.Branch)
	if why := a.s.MoveThereRefused(sp.ID, c.RemEnv, branch); why != "" {
		return ValidationError{why}
	}
	takesTabs := c.WithShells || branch == own.Branch
	if why := a.s.MoveTypedRefused(own.ID, c.RemEnv, !takesTabs || c.EndTyped); why != "" {
		return ValidationError{why}
	}
	var ignored []string
	for _, p := range c.Ignored {
		if p = strings.TrimSpace(p); p != "" && !slices.Contains(ignored, p) {
			ignored = append(ignored, p)
		}
	}
	if why := a.s.MoveConversationRefused(c.PaneID, c.RemEnv); why != "" {
		return ValidationError{why}
	}
	restart, why := a.s.moveRestarts(own, c.Restart)
	if why != "" {
		return ValidationError{why}
	}
	if !takesTabs {
		restart = nil
	}
	if c.Remember != nil {
		r := *c.Remember
		r.Place = c.RemEnv
		_ = a.rememberIgnored(sp.ID, r)
	}
	a.beginMove(a.s.pane(c.PaneID), PendingContinue{Name: branch, To: c.RemEnv, Goes: true, Open: true, Moves: true, From: own.ID, Now: c.Now, OwnBranch: branch == own.Branch, AskedBy: c.AskedBy})
	a.emit(MoveAgentRequested{PaneID: c.PaneID, Move: a.s.pane(c.PaneID).MoveBegun.ID, RemEnv: c.RemEnv, Branch: branch, RemoveThere: c.RemoveThere, Ignored: ignored, WithShells: c.WithShells, Replace: c.Replace, Along: along,
		Part: MovedPart(a.s.placeName(c.RemEnv), a.s.placeName(own.RemEnv)), Now: c.Now, Restart: restart})
	if c.Now {
		now := append([]ID{c.PaneID}, along...)
		if takesTabs {
			now = append(now, a.s.carriedPanes(own.ID, c.RemEnv, true)...)
		}
		a.moveNowAsked(now)
	}
	if takesTabs && c.EndTyped {
		a.endTyped(own.ID, c.RemEnv)
	}
	return nil
}

func (a *applier) moveNowAsked(panes []ID) {
	var stop []ID
	held := len(panes) > 0 && a.s.moveNowHeld(a.s.pane(panes[0]))
	for _, id := range panes {
		p := a.s.pane(id)
		if p == nil {
			continue
		}
		p.MoveNow = true
		if held {
			continue
		}
		if ag := a.s.agentByPane(id); ag != nil && ag.InTurn() && a.s.moveAsks(ag) == WaitNone && !p.RemEnvLinkDown {
			stop = append(stop, id)
			a.moveStopBegins(p)
		}
	}
	if len(stop) > 0 {
		a.emit(MoveInterruptAsked{Panes: stop})
	}
}

func (a *applier) moveCutsTurn(ag *Agent) {
	p := a.s.pane(ag.PaneID)
	if p == nil {
		return
	}
	if pc := p.ContinueNext; pc != nil && pc.Moves && !pc.Starting && (pc.Now || p.MoveNow) {
		next := pc.clone()
		next.Cut = true
		p.ContinueNext = &next
		return
	}
	if p.MoveNow {
		p.MoveCut = true
	}
}

func (a *applier) moveNow(c MoveNow) error {
	p := a.s.pane(c.PaneID)
	if p == nil {
		return NotFoundError{"pane", c.PaneID}
	}
	if p.ContinueNext == nil && p.MoveBegun != nil && p.MoveBegun.Moves {
		if p.MoveBegun.Now {
			return nil
		}
		next := p.MoveBegun.clone()
		next.Now = true
		p.MoveBegun = &next
		a.emit(PaneChanged{p.ID})
		now := append([]ID{c.PaneID}, a.s.MoveAlong(c.PaneID)...)
		if pc := p.MoveBegun; pc.Shells || pc.OwnBranch {
			now = append(now, a.s.carriedPanes(pc.From, a.s.moveTo(pc), true)...)
		}
		a.moveNowAsked(now)
		return nil
	}
	if p.ContinueNext == nil || !p.ContinueNext.Moves {
		return ValidationError{"no move is waiting on this agent"}
	}
	if p.ContinueNext.Starting {
		return ValidationError{"the move is already in progress"}
	}
	lead := c.PaneID
	if p.ContinueNext.Along != "" {
		lead = p.ContinueNext.Along
	}
	panes := []ID{lead}
	for _, ag := range a.s.Agents {
		if q := a.s.pane(ag.PaneID); q != nil && q.ContinueNext != nil && q.ContinueNext.Along == lead {
			panes = append(panes, ag.PaneID)
		}
	}
	for _, id := range panes {
		q := a.s.pane(id)
		if q == nil || q.ContinueNext == nil || q.ContinueNext.Starting {
			continue
		}
		if q.ContinueNext.Now {
			if a.s.moveNowHeld(q) {
				continue
			}
			if ag := a.s.agentByPane(id); ag != nil && a.s.turnHeld(q, ag) && !moveStopCurrent(q) {
				last := q.ContinueNext.NowSince
				if q.ContinueNext.EscAgain.After(last) {
					last = q.ContinueNext.EscAgain
				}
				if !a.now.Before(last.Add(MoveNowAfter)) {
					q.ContinueNext.EscAgain = a.now
					a.emit(MoveInterruptAsked{Panes: []ID{id}})
				}
				continue
			}
		}
		next := q.ContinueNext.clone()
		next.Now = true
		next.AsksAgain = false
		q.ContinueNext = &next
		a.emit(PaneChanged{id})
		a.continueMayGo(q)
	}
	if lp := a.s.pane(lead); lp != nil && a.s.carriedHolds(lp.ContinueNext) && !a.s.moveNowHeld(lp) {
		a.emit(MoveInterruptAsked{Panes: a.s.carriedPanes(lp.ContinueNext.From, a.s.moveTo(lp.ContinueNext), true)})
	}
	return nil
}

func (a *applier) moveLinkBack(p *Pane) {
	if p.ContinueNext != nil && p.ContinueNext.Moves {
		a.continueMayGo(p)
	}
}

func (a *applier) goOnAfterMove(c GoOnAfterMove) error {
	ag := a.s.agent(c.AgentID)
	if ag == nil {
		return NotFoundError{"agent", c.AgentID}
	}
	if c.To != "" {
		return a.goOnAfterDidntMove(ag, c)
	}
	text := strings.TrimSpace(c.Text)
	if text == "" {
		return ValidationError{"nothing to type"}
	}
	if slices.ContainsFunc(ag.Outbox, func(o OutboxItem) bool { return o.Text == text }) {
		return nil
	}
	ag.Outbox = append(ag.Outbox, OutboxItem{ID: a.s.newID("ob"), WorktreeID: ag.WorktreeID, Text: text, ByOthers: true, Bentos: true, Created: a.now})
	ag.OutboxHeld = false
	a.emit(OutboxChanged{ag.ID})
	if p := a.s.pane(ag.PaneID); p != nil && p.StartErrorStopped && p.StopLeft == nil {
		return a.apply(RestartPane{PaneID: p.ID})
	}
	return nil
}

func (a *applier) goOnAfterDidntMove(ag *Agent, c GoOnAfterMove) error {
	line := WakeLine(MoveDidntWakeWords(c.To, c.From))
	if ag.Rewake != nil && ag.Rewake.Text == line || slices.ContainsFunc(ag.Outbox, func(o OutboxItem) bool { return o.Text == line }) {
		return nil
	}
	p := a.s.pane(ag.PaneID)
	stopped := p != nil && p.StartErrorStopped && p.StopLeft == nil
	f, _ := FactsOf(a.s.paneKind(ag.PaneID))
	byHook := stopped && f.WakesByHook
	a.wakeAgent(ag, byHook, line)
	if !byHook {
		ag.OutboxHeld = false
	}
	if stopped {
		return a.apply(RestartPane{PaneID: p.ID})
	}
	return nil
}

func (s *State) MoveTurnCut(paneID ID) bool {
	p := s.pane(paneID)
	return p != nil && p.MoveCut
}

type MoveFacts struct {
	Ready                           bool
	Uncommitted                     []string
	GitOpen                         string
	UncommittedSize                 int64
	Ignored                         []MoveIgnored
	Unsaved                         []string
	Secrets                         []string
	Stashes                         int
	Compose, Volumes                []string
	There                           []MoveCommit
	Free                            int64
	ThereReading                    bool
	ThereErr                        string
	ThereFolder, ThereFolderErr     string
	ThereFolderSaid                 bool
	ThereTaken, ThereTakenNote      string
	ThereHeld                       string
	BesideBranch                    string
	BesideTried                     bool
	BesideSkipped, BesideSkippedWhy string
	BesideLeft                      []string
	ThereListErr                    string
	ThereUnread                     string
	ReadSince                       time.Time
	CopyTime                        string
	StayedCommits                   int
	StayedRead                      bool
	StayedErr                       string
	Reads                           []MoveRead
	ThereCapped                     bool
	StayedTakes                     bool
	StayedStay                      StayedStay
	Err                             string
}

func (f MoveFacts) StayedCommitsLine(st StayedFacts, branch string) (line string, keeps bool) {
	switch {
	case f.StayedErr != "":
		return StayedCommitsUnread(branch, st.From), true
	case f.StayedRead && f.StayedCommits > 0 && f.StayedTakes:
		return StayedCommitsGo(f.StayedCommits, st.From, st.Name, st.To), false
	case f.StayedRead && f.StayedCommits > 0 && f.StayedStay.Kind != "":
		return StayedCommitsStay(f.StayedCommits, st.From, f.StayedStay.Words(st.Name, st.To, branch)), true
	case f.StayedRead && f.StayedCommits > 0:
		return StayedCommitsBefore(f.StayedCommits, st.From, st.Name, st.To), true
	}
	return "", false
}

func (f MoveFacts) CopySize() int64 {
	n := f.UncommittedSize
	for _, ig := range f.Ignored {
		if !ig.Over {
			n += ig.Size
		}
	}
	return n
}

func LooksSecret(path string) bool {
	base := strings.ToLower(path[strings.LastIndexByte(strings.TrimSuffix(path, "/"), '/')+1:])
	base = strings.TrimSuffix(base, "/")
	switch {
	case base == ".env" || strings.HasPrefix(base, ".env."):
		return !strings.HasSuffix(base, ".example") && !strings.HasSuffix(base, ".sample")
	case strings.Contains(base, "credentials") || strings.Contains(base, "secret"):
		return true
	case strings.HasSuffix(base, ".pem") || strings.HasSuffix(base, ".key") || strings.HasSuffix(base, ".p12"):
		return true
	case base == "id_rsa" || base == "id_ed25519" || base == ".netrc" || base == ".npmrc" || base == ".pypirc":
		return true
	}
	return false
}

type MoveCommit struct {
	Oid, Subject, Author, When, Elsewhere string
	LooksEarlier                          bool
}

type MoveIgnored struct {
	Path string
	Size int64
	Over bool
}

const MoveIgnoredCap = 200 << 20

func (s *State) PlaceName(remEnv ID) string { return s.placeName(remEnv) }

type LeftFolder struct {
	SpaceID ID        `json:"spaceId"`
	RemEnv  ID        `json:"remoteEnvironment,omitempty"`
	Path    string    `json:"path"`
	At      time.Time `json:"at"`
}

const leftFoldersKept = 50

type LeaveFolder struct{ WorktreeID ID }

func (LeaveFolder) isCommand() {}

func (a *applier) leaveFolder(c LeaveFolder) error {
	sp, wt := a.s.worktree(c.WorktreeID)
	if wt == nil {
		return NotFoundError{"worktree", c.WorktreeID}
	}
	i := slices.IndexFunc(sp.Worktrees, func(w Worktree) bool { return w.ID == c.WorktreeID })
	switch {
	case i == 0:
		return ValidationError{"the main checkout stays"}
	case len(wt.Tabs) > 0:
		return ValidationError{wt.DisplayName() + " has tabs open"}
	case wt.Removing:
		return ValidationError{"the worktree is being removed"}
	}
	left := LeftFolder{SpaceID: sp.ID, RemEnv: wt.RemEnv, Path: wt.Path, At: a.now}
	id, branch := wt.ID, wt.Branch
	agents := a.forgetWorktree(id)
	sp.Worktrees = slices.Delete(sp.Worktrees, i, i+1)
	if a.s.ActiveWorktreeID == id {
		a.s.ActiveWorktreeID = ""
	}
	a.s.LeftByMoves = append(a.s.LeftByMoves, left)
	if n := len(a.s.LeftByMoves); n > leftFoldersKept {
		a.s.LeftByMoves = slices.Clone(a.s.LeftByMoves[n-leftFoldersKept:])
	}
	a.emit(WorktreeRemoved{ID: id, SpaceID: sp.ID, Branch: branch, Path: left.Path, AgentIDs: agents})
	return nil
}

func (s *State) leftByMove(space ID, f WorktreeInfo) bool {
	return slices.ContainsFunc(s.LeftByMoves, func(l LeftFolder) bool {
		return l.SpaceID == space && l.RemEnv == f.RemEnv && l.Path == f.Path
	})
}

type TakePlace struct {
	Worktree, Of ID
	Left         string
}

type LeftTip struct {
	RemEnv ID     `json:"remoteEnvironment,omitempty"`
	Branch string `json:"branch"`
	Oid    string `json:"oid"`
}

func (w Worktree) LeftTipAt(remEnv ID, branch string) string {
	for _, l := range w.LeftTips {
		if l.RemEnv == remEnv && l.Branch == branch {
			return l.Oid
		}
	}
	return ""
}

func (s *State) MovedAwayFrom(space, place ID, branch string) (ID, string) {
	sp, ok := s.Space(space)
	if !ok || branch == "" || branch == "HEAD" {
		return "", ""
	}
	for i := range sp.Worktrees {
		w := &sp.Worktrees[i]
		if tip := w.LeftTipAt(place, branch); tip != "" && w.RemEnv != place && !w.Removing {
			return w.ID, tip
		}
	}
	return "", ""
}

func leftTipsAfter(tips []LeftTip, from, to ID, branch, left string) []LeftTip {
	out := slices.DeleteFunc(slices.Clone(tips), func(l LeftTip) bool { return l.RemEnv == from || l.RemEnv == to })
	if left != "" && branch != "" && branch != "HEAD" {
		out = append(out, LeftTip{RemEnv: from, Branch: branch, Oid: left})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (TakePlace) isCommand() {}

func (a *applier) takePlace(c TakePlace) error {
	sp, wt := a.s.worktree(c.Worktree)
	if wt == nil {
		return NotFoundError{"worktree", c.Worktree}
	}
	osp, of := a.s.worktree(c.Of)
	detached := wt.Branch == "" || wt.Branch == "HEAD"
	switch {
	case of == nil:
		return NotFoundError{"worktree", c.Of}
	case osp.ID != sp.ID || (of.Branch != wt.Branch && !detached) || of.RemEnv == wt.RemEnv || c.Of == c.Worktree:
		return ValidationError{"only a worktree of the same branch at another place takes its place"}
	case wt.Removing || of.Removing:
		return ValidationError{"the worktree is being removed"}
	}
	from, to := wt.RemEnv, of.RemEnv
	wt.Path, of.Path = of.Path, wt.Path
	if detached {
		wt.Branch, of.Branch = of.Branch, wt.Branch
	}
	wt.LeftTips = leftTipsAfter(wt.LeftTips, from, to, wt.Branch, c.Left)
	wt.RemEnv, of.RemEnv = of.RemEnv, wt.RemEnv
	wt.RemEnvFolder, of.RemEnvFolder = of.RemEnvFolder, wt.RemEnvFolder
	wt.Gone, of.Gone = of.Gone, wt.Gone
	wt.TabStrip, of.TabStrip = of.TabStrip, wt.TabStrip
	wt.MoveWrote, of.MoveWrote = of.MoveWrote, wt.MoveWrote
	swap := func(id ID) ID {
		switch id {
		case wt.ID:
			return of.ID
		case of.ID:
			return wt.ID
		}
		return id
	}
	for i := range a.s.Agents {
		a.s.Agents[i].WorktreeID = swap(a.s.Agents[i].WorktreeID)
	}
	for i := range a.s.Recent {
		a.s.Recent[i].WorktreeID = swap(a.s.Recent[i].WorktreeID)
	}
	for i := range a.s.Agents {
		if p := a.s.pane(a.s.Agents[i].PaneID); p != nil && p.ContinueNext != nil {
			pc := p.ContinueNext.clone()
			pc.WorktreeID, pc.From = swap(pc.WorktreeID), swap(pc.From)
			p.ContinueNext = &pc
		}
	}
	a.s.ActiveWorktreeID = swap(a.s.ActiveWorktreeID)
	return nil
}

type UndoReplace struct {
	WorktreeID ID
	Ref        string
}

func (UndoReplace) isCommand() {}

type UndoReplaceRequested struct {
	WorktreeID ID
	Ref        string
}

func (UndoReplaceRequested) isEvent() {}

func (a *applier) undoReplace(c UndoReplace) error {
	if _, wt := a.s.worktree(c.WorktreeID); wt == nil {
		return NotFoundError{"worktree", c.WorktreeID}
	}
	a.emit(UndoReplaceRequested(c))
	return nil
}

func SizeWords(n int64) string {
	switch {
	case n < 1<<20:
		return strconv.FormatInt(max((n+512)>>10, 1), 10) + " KB"
	case n < 1<<30:
		return strconv.FormatInt((n+(1<<19))>>20, 10) + " MB"
	}
	return strconv.FormatFloat(float64(n)/(1<<30), 'f', 1, 64) + " GB"
}

type MoveEmptyWorktree struct {
	WorktreeID    ID
	RemEnv        ID
	Branch        string
	RemoveThere   bool
	Ignored       []string
	Replace       bool
	EndTyped      bool
	Now           bool
	Without       string
	Restart       []MoveRestart
	Remember      *IgnoredChoice
	IgnoredPicked *IgnoredMode
}

func (MoveEmptyWorktree) isCommand() {}

type MoveEmptyWorktreeRequested struct {
	WorktreeID  ID
	RemEnv      ID
	Branch      string
	RemoveThere bool
	Ignored     []string
	Replace     bool
	Without     string
	Restart     []MoveRestart
}

func (MoveEmptyWorktreeRequested) isEvent() {}

type MoveEmptyWorktreeEnded struct {
	WorktreeID ID
	Gone       ID
}

func (MoveEmptyWorktreeEnded) isCommand() {}

func (a *applier) moveEmptyWorktree(c MoveEmptyWorktree) error {
	sp, wt := a.s.worktree(c.WorktreeID)
	if wt == nil {
		return NotFoundError{"worktree", c.WorktreeID}
	}
	if len(a.s.MovingAgents(wt.ID)) > 0 {
		return ValidationError{"an agent works in " + wt.DisplayName() + ": it moves with its agents"}
	}
	if why := a.s.moveEmptyRefused(*wt, a.now); why != "" {
		return ValidationError{why}
	}
	if why := a.s.MoveTypedRefused(wt.ID, c.RemEnv, c.EndTyped); why != "" {
		return ValidationError{why}
	}
	if why := a.s.MoveCarriedRefused(wt.ID, c.RemEnv, c.Now); why != "" {
		return ValidationError{why}
	}
	if c.RemEnv == wt.RemEnv {
		return ValidationError{"already on " + a.s.placeName(wt.RemEnv)}
	}
	if !slices.Contains(a.s.movePlacesOf(sp.ID, *wt, a.now), c.RemEnv) {
		if h := a.s.remEnv(c.RemEnv); h == nil {
			return NotFoundError{"remote environment", c.RemEnv}
		} else if why := a.s.RemEnvPlaceWhy(*h, sp.ID, a.now); why != "" {
			return ValidationError{h.Name + " " + why}
		}
		return ValidationError{"it can't move to " + a.s.placeName(c.RemEnv)}
	}
	if why := a.s.WorktreePlace(*wt).KeepsOldFolderWhy(); c.RemoveThere && why != "" {
		return ValidationError{why}
	}
	branch := cmpOr(strings.TrimSpace(c.Branch), wt.Branch)
	if why := a.s.MoveThereRefused(sp.ID, c.RemEnv, branch); why != "" {
		return ValidationError{why}
	}
	var ignored []string
	for _, p := range c.Ignored {
		if p = strings.TrimSpace(p); p != "" && !slices.Contains(ignored, p) {
			ignored = append(ignored, p)
		}
	}
	restart, why := a.s.moveRestarts(*wt, c.Restart)
	if why != "" {
		return ValidationError{why}
	}
	a.s.MovingWorktrees = append(a.s.MovingWorktrees, wt.ID)
	own := branch == wt.Branch && c.RemEnv != wt.RemEnv
	a.s.WorktreeMoves = append(a.s.WorktreeMoves, WorktreeMove{ID: a.s.newID("mv"), WorktreeID: wt.ID, Name: wt.DisplayName(), RemEnv: c.RemEnv, From: wt.RemEnv,
		Branch: branch, RemoveThere: c.RemoveThere, Ignored: ignored, Replace: c.Replace, Without: c.Without, OwnBranch: &own, Running: true, Restart: restart})
	a.emit(MoveEmptyWorktreeRequested{WorktreeID: wt.ID, RemEnv: c.RemEnv, Branch: branch, RemoveThere: c.RemoveThere, Ignored: ignored, Replace: c.Replace, Without: c.Without, Restart: restart})
	if c.Remember != nil {
		r := *c.Remember
		r.Place = c.RemEnv
		_ = a.rememberIgnored(sp.ID, r)
	}
	if c.EndTyped {
		a.endTyped(wt.ID, c.RemEnv)
	}
	if c.Now {
		if panes := a.s.carriedPanes(wt.ID, c.RemEnv, true); len(panes) > 0 {
			a.emit(MoveInterruptAsked{Panes: panes})
		}
	}
	return nil
}

func (s *State) MoveModelReach(paneID, remEnv ID, keyed []string) (model string, r OpencodeReach, ok bool) {
	sp, _, _, found := s.Pane(paneID)
	ag := s.agentByPane(paneID)
	if !found || ag == nil || ag.Model == "" {
		return "", OpencodeReach{}, false
	}
	if _, own := OwnProviderSignIn(AgentKindOfName(ag.Name)); !own {
		return "", OpencodeReach{}, false
	}
	if h, ok := s.RemEnv(remEnv); ok {
		return ag.Model, s.PaneReachOnRemEnv(paneID, h, ag.Model, keyed), true
	}
	return ag.Model, s.OpencodeModelReach(ag.Model, remEnv, sp.Sandbox.On(), keyed), true
}
