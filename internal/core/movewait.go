package core

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

const BackgroundActivity = "Waiting for background agents"

type MoveWaitRow int

const (
	MoveWaitsTurn MoveWaitRow = iota
	MoveWaitsOnYou
	MoveWaitsAnswerAndBackground
	MoveWaitsBackground
	MoveWaitsCall
)

type MoveWait struct {
	Row        MoveWaitRow
	What       string
	Where      string
	Background int
	Tool       string
}

func MoveCallWaitWords(tool string) string {
	return "when the " + tool + " call it runs ends"
}

func (s *State) MoveWaitOf(ag *Agent) MoveWait {
	if what, where := s.moveWaitName(ag); what != "" {
		return MoveWait{Row: MoveWaitsOnYou, What: what, Where: where}
	}
	if tool := s.CallBesideAsk(ag); tool != "" && s.ownAskForMove(ag) != WaitNone {
		return MoveWait{Row: MoveWaitsCall, Tool: tool}
	}
	switch {
	case ag.Held() && !ag.Waiting.Subagent && ag.Subagents > 0:
		return MoveWait{Row: MoveWaitsAnswerAndBackground, Background: ag.Subagents}
	case ag.Subagents > 0 && ag.Activity == BackgroundActivity:
		return MoveWait{Row: MoveWaitsBackground, Background: ag.Subagents}
	}
	return MoveWait{Row: MoveWaitsTurn}
}

func (s *State) moveWaitName(ag *Agent) (what, where string) {
	k := s.WaitKindOf(ag)
	asks := s.MCPAsksOf(ag.PaneID)
	switch {
	case k == WaitPermission && slices.ContainsFunc(asks, func(a MCPAsk) bool { return ForwardsPort(a.Server, a.Tool) }):
		return "a port to forward", "on this tab's bar"
	case k == WaitPermission && (ag.Waiting.Bento || len(asks) > 0), k == WaitRead, k == WaitHold:
		return "a call to allow", "on this tab's bar"
	case k == WaitCard:
		return "its card", ""
	case k == WaitSignIn:
		return "a sign-in", "on this tab's bar"
	case k == WaitStart && !ag.StartHeld:
		return "its key", "on this tab's bar"
	case k == WaitStart:
		return "how it starts", "on this tab"
	}
	return "", ""
}

func (s *State) MoveRefusesRestart(paneID ID, now time.Time) string {
	return s.moveRefusesRestartAs(paneID, now, "")
}

func (s *State) moveRefusesRestartAs(paneID ID, now time.Time, who string) string {
	why, _ := s.entryRefused(paneID, now, who)
	return why
}

type refusalKind string

const (
	refusesNone        refusalKind = ""
	refusesLeft        refusalKind = "its files left: waits to be finished"
	refusesStopEnding  refusalKind = "its Stop ends the program"
	refusesStopSilent  refusalKind = "its Stop's owner didn't answer"
	refusesStopLost    refusalKind = "its Stop's owner lists nothing of it"
	refusesStopLeft    refusalKind = "a cancelled Stop still ends the program"
	refusesMayStillRun refusalKind = "its program may still run"
	refusesBegun       refusalKind = "its move is begun, its target not known yet"
	refusesBegunTo     refusalKind = "its move is begun to a known target"
	refusesRunning     refusalKind = "its move runs"
	refusesWaits       refusalKind = "its move waits for the turn"
	refusesSettling    refusalKind = "its cut move is read first"
)

func (s *State) begunTargetKnown(paneID ID, pc PendingContinue) bool {
	if _, wt := s.worktree(pc.WorktreeID); wt != nil {
		return true
	}
	sp, _, _, ok := s.Pane(paneID)
	if !ok {
		return false
	}
	return slices.ContainsFunc(sp.Worktrees, func(w Worktree) bool { return w.Branch == pc.Name && w.RemEnv == pc.To })
}

var refusalKinds = []refusalKind{refusesLeft, refusesStopEnding, refusesStopSilent, refusesStopLost, refusesStopLeft, refusesMayStillRun, refusesBegun, refusesBegunTo, refusesRunning, refusesWaits, refusesSettling}

func (s *State) refusedWith(paneID ID, now time.Time, who, why string) error {
	if w, kind := s.entryRefused(paneID, now, who); kind == refusesMayStillRun && w == why {
		return WayOnError{ValidationError: ValidationError{why}, Label: "Start It Again", Cmd: RestartPane{PaneID: paneID, Stopped: true}, Alone: true}
	}
	return ValidationError{why}
}

func (s *State) entryRefused(paneID ID, now time.Time, who string) (string, refusalKind) {
	p := s.pane(paneID)
	if p == nil {
		return "", refusesNone
	}
	if why := s.settlingRefuses(paneID, who); why != "" {
		return why, refusesSettling
	}
	if why := s.moveLeftRefuses(paneID); why != "" {
		return why, refusesLeft
	}
	agent := cmpOr(who, s.agentNameOfPaneOr(paneID))
	if why := s.moveStopRefusesAs(paneID, agent); why != "" {
		switch p.MoveStop.Failed {
		case "":
			return why, refusesStopEnding
		case MoveStopTermUnknown:
			return why, refusesStopLost
		}
		return why, refusesStopSilent
	}
	if why := s.stopLeftRefusesStartAs(paneID, agent); why != "" {
		return why, refusesStopLeft
	}
	if s.MoveMayStillRun(paneID) {
		return agent + " may still run " + RunsOn(s.MoveStopPlace(paneID)) + ": Start It Again takes it up, or a move ends it first.", refusesMayStillRun
	}
	if pc := p.MoveBegun; pc != nil && pc.Moves {
		if !s.begunTargetKnown(paneID, *pc) {
			return agent + "'s move is starting: it starts at its new place once the move ends", refusesBegun
		}
		return s.movingNowWords(paneID, *pc, agent), refusesBegunTo
	}
	pc := p.ContinueNext
	if pc == nil || !pc.Moves {
		return "", refusesNone
	}
	if pc.Starting {
		return s.movingNowWords(paneID, *pc, agent), refusesRunning
	}
	return s.moveWaitsSentenceAs(paneID, now, agent), refusesWaits
}

func (s *State) SettlingMove(paneID ID) (ID, PendingContinue, bool) {
	if p := s.pane(paneID); p != nil && p.ContinueNext != nil && p.ContinueNext.Settling {
		return paneID, *p.ContinueNext, true
	}
	for i := range s.Spaces {
		wts := s.Spaces[i].Worktrees
		for j := range wts {
			tabs := wts[j].Tabs
			for k := range tabs {
				panes := tabs[k].Panes
				for l := range panes {
					if pc := panes[l].ContinueNext; pc != nil && pc.Settling && pc.Pane == paneID {
						return panes[l].ID, *pc, true
					}
				}
			}
		}
	}
	for _, m := range s.WorktreeMoves {
		if m.Agent != nil && m.Agent.Continue.Settling && (m.Agent.Pane == paneID || m.Agent.Continue.Pane == paneID) {
			return m.Agent.Pane, m.Agent.Continue, true
		}
	}
	return "", PendingContinue{}, false
}

func (s *State) settlingRefuses(paneID ID, who string) string {
	src, pc, ok := s.SettlingMove(paneID)
	if !ok {
		return ""
	}
	if m, closed := s.AgentMoveOf(src); closed {
		who = cmpOr(who, m.Agent.Name)
	}
	agent, to := s.movingTo(src, pc, cmpOr(who, s.agentNameOfPaneOr(src)))
	return agent + "'s move to " + to + " was cut by a quit: bento reads whether it already works there first"
}

func (s *State) MoveWaitSays(paneID ID, now time.Time) (when, buttons string, ok bool) {
	if _, _, waits := s.MoveWaits(paneID); !waits {
		return "", "", false
	}
	p := s.pane(paneID)
	pc := p.ContinueNext
	agent := cmpOr(s.agentNameOfPane(paneID), string(AgentClaude))
	ag := s.agentByPane(paneID)
	switch {
	case p.RemEnvLinkDown:
		host := ""
		if _, wt := s.worktree(pc.From); wt != nil {
			host = s.placeName(wt.RemEnv)
		}
		return "once " + cmpOr(host, "its remote environment") + " answers", "Cancel or Try Now", true
	case ag != nil && pc.Now && s.turnHeld(p, ag) && pc.NowSince.IsZero() && s.moveNowHeld(p):
		return MoveNowHeldWords(s.moveToName(*pc)) + ", then its turn stops", "Cancel", true
	case ag != nil && pc.Now && s.turnHeld(p, ag) && !pc.NowSince.IsZero():
		if p.MoveNoEsc || !now.IsZero() && !now.Before(pc.NowSince.Add(MoveNowAfter)) {
			return "though it didn't stop at Esc", "Cancel or Stop " + agent + " and Move", true
		}
		return "once its turn stops", "Cancel", true
	case ag == nil:
		return "when its turn ends", "Cancel or Move Now", true
	case !pc.Now && s.LooksStopped(paneID):
		return "once it confirms its turn ended (it looks done with it already)", "Cancel or Move Now", true
	}
	switch w := s.MoveWaitOf(ag); w.Row {
	case MoveWaitsOnYou:
		if w.Where != "" {
			return "after it waits for you (" + w.What + ", " + w.Where + ")", "Cancel or Move Now", true
		}
		return "after it waits for you (" + w.What + ")", "Show It, Cancel or Move Now", true
	case MoveWaitsAnswerAndBackground, MoveWaitsBackground:
		return "when its " + pluralWord(w.Background, "background agent ends", "background agents end"), "Cancel or Move Now", true
	case MoveWaitsCall:
		return MoveCallWaitWords(w.Tool), "Cancel or Move Now", true
	}
	return "when its turn ends", "Cancel or Move Now", true
}

func (s *State) MoveWaitsSentence(paneID ID, now time.Time) string {
	return s.moveWaitsSentenceAs(paneID, now, "")
}

func (s *State) moveWaitsSentenceAs(paneID ID, now time.Time, who string) string {
	when, buttons, ok := s.MoveWaitSays(paneID, now)
	if !ok {
		return ""
	}
	to, _, _ := s.MoveWaits(paneID)
	return cmpOr(who, cmpOr(s.agentNameOfPane(paneID), string(AgentClaude))) + " already waits to move to " + to + " " + when + ": " + buttons + " on its tab's bar"
}

type MoveStop struct {
	Move       ID        `json:"move"`
	Since      time.Time `json:"since"`
	Failed     string    `json:"failed,omitempty"`
	Helper     bool      `json:"helper,omitempty"`
	Watch      MoveWatch `json:"-"`
	WatchSince time.Time `json:"-"`
	Held       string    `json:"held,omitempty"`
}

type MoveWatch int

const (
	MoveWatchNone MoveWatch = iota
	MoveWatching
	MoveWatchWritten
)

const MoveWatchFor = 10 * time.Second

type MoveConvWatchAsked struct {
	PaneID ID
	Move   ID
}

func (MoveConvWatchAsked) isEvent() {}

type MoveConvWatched struct {
	PaneID  ID
	Move    ID
	Written bool
	Unread  bool
	Down    string
}

func (MoveConvWatched) isCommand() {}

type MoveOnConversationsWord struct {
	PaneID ID
	Place  string
}

func (MoveOnConversationsWord) isEvent() {}

const MoveStopAnswer = 15 * time.Second

const MoveStopTermUnknown = "its terminal is unknown there"

func MoveStopTermUnknownWords(place, agent string) string {
	return place + " restarted and lost track of " + agent + ", so it can't say whether " + agent + " still runs"
}

const MoveWatchingWords = "bento watches its conversation there for 10 s: nothing written means it has most likely stopped. Nothing written so far."

const MoveWrittenWords = "Its conversation there was written to in the last 10 s."

func MoveStopGoesOnWords(agent string) string {
	return "If " + agent + " still runs there, what it writes after this stays in the old folder. bento keeps that folder and tells you where."
}

func MoveStopLostDetail(place, agent string, w MoveWatch) string {
	words := MoveStopTermUnknownWords(place, agent) + "."
	switch w {
	case MoveWatching:
		return words + " " + MoveWatchingWords
	case MoveWatchWritten:
		return words + " " + MoveWrittenWords
	}
	return words
}

func MoveUnconfirmedTitle(agent, from, to string) string {
	return "Moved " + agent + " to " + to + ", but " + from + " never confirmed it stopped there"
}

func MoveUnconfirmedBody(from, folder string) string {
	return "If it still runs " + RunsOn(from) + " it writes into its old folder there, " + folder + ", which bento kept. Show Worktree opens it: look for changes made after the move."
}

func (s *State) MoveWatchOf(paneID ID) MoveWatch {
	p := s.pane(paneID)
	if p == nil || p.MoveStop == nil || p.MoveStop.Failed != MoveStopTermUnknown {
		return MoveWatchNone
	}
	return p.MoveStop.Watch
}

type MoveStopEnded struct {
	PaneID ID
	Move   ID
	Why    string
}

func (MoveStopEnded) isCommand() {}

func MoveGitUnreadWords(folder, from, why string) string {
	return "bento couldn't read " + folder + "'s git state on " + from + " (" + why + "). Nothing moved."
}

func MoveEscNotSentWords(agent, why string) string {
	if why == "" {
		return "Esc didn't reach " + agent
	}
	return "Esc didn't reach " + agent + " (" + why + ")"
}

func MoveBackgroundWords(n int) string {
	return "its " + pluralWord(n, "background agent still works", "background agents still work") + ": Esc doesn't stop them"
}

func MoveOwnerSilentWords(place, agent string) string {
	return place + " didn't answer: " + agent + " may still run there"
}

type MoveNowState int

const (
	MoveNowNone MoveNowState = iota
	MoveNowStopping
	MoveNowNoEsc
	MoveNowBackground
	MoveNowNotStopped
	MoveNowEnding
	MoveNowOwnerSilent
	MoveNowOwnerLost
	MoveNowStopHeld
	MoveNowHeld
)

func (st MoveNowState) Offers() bool {
	return st == MoveNowNoEsc || st == MoveNowBackground || st == MoveNowNotStopped
}

func MoveStopHeldWords(agent, held string) string {
	return "bento reads " + held + " before it stops " + agent
}

func (s *State) MoveNowStateOf(paneID ID, now time.Time) MoveNowState {
	p := s.pane(paneID)
	if p == nil {
		return MoveNowNone
	}
	if st := p.MoveStop; st != nil {
		switch {
		case st.Held != "":
			return MoveNowStopHeld
		case st.Failed == "":
			return MoveNowEnding
		case st.Failed == MoveStopTermUnknown:
			return MoveNowOwnerLost
		}
		return MoveNowOwnerSilent
	}
	pc := p.ContinueNext
	if pc == nil {
		pc = p.MoveBegun
	}
	if pc == nil || !pc.Moves || !pc.Now || pc.Starting || p.RemEnvLinkDown {
		return MoveNowNone
	}
	ag := s.agentByPane(paneID)
	if ag == nil || !s.turnHeld(p, ag) {
		return MoveNowNone
	}
	if pc.NowSince.IsZero() {
		if s.moveNowHeld(p) {
			return MoveNowHeld
		}
		return MoveNowNone
	}
	switch {
	case p.MoveNoEsc:
		return MoveNowNoEsc
	case s.LooksStopped(paneID):
		return MoveNowNotStopped
	case s.MoveWaitOf(ag).Row == MoveWaitsBackground:
		return MoveNowBackground
	case !now.IsZero() && !now.Before(pc.NowSince.Add(MoveNowAfter)):
		return MoveNowNotStopped
	}
	return MoveNowStopping
}

func (a *applier) stopForMoveAsked(c StopForMove) error {
	p := a.s.pane(c.PaneID)
	if p == nil {
		return NotFoundError{"pane", c.PaneID}
	}
	if p.MoveStop != nil {
		if p.MoveStop.Failed == "" {
			return nil
		}
		if p.MoveStop.Failed == MoveStopTermUnknown {
			if p.MoveStop.Watch == MoveWatching {
				return ValidationError{a.s.MoveStopRefuses(p.ID)}
			}
			a.emit(MoveOnUsersWord{PaneID: p.ID, Place: a.s.MoveStopPlace(p.ID)})
			return a.moveGoesOnUnconfirmed(p)
		}
		p.MoveStop.Failed, p.MoveStop.Since = "", a.now
		a.emit(PaneChanged{p.ID})
		a.emit(MoveStopAsked{PaneID: c.PaneID})
		return nil
	}
	pc := p.ContinueNext
	if pc == nil && p.MoveBegun != nil && p.MoveBegun.Moves && p.MoveBegun.Now {
		pc = p.MoveBegun
	}
	if pc == nil || !pc.Moves || !pc.Now || pc.Starting {
		return ValidationError{"no move now waits on this agent"}
	}
	if pc.ID == "" {
		pc.ID = a.s.newID("mv")
	}
	_, wt, _, _ := a.s.Pane(p.ID)
	p.MoveStop = &MoveStop{Move: pc.ID, Since: a.now, Helper: helperEnds(wt, *p, nil)}
	a.moveEndBegins(p)
	a.emit(PaneChanged{p.ID})
	a.emit(MoveStopAsked{PaneID: c.PaneID})
	return nil
}

func (a *applier) moveStopAnswered(c MoveStopEnded) error {
	p := a.s.pane(c.PaneID)
	if p == nil {
		a.closedStopAnswered(c)
		return nil
	}
	if left := p.StopLeft; left != nil && left.Move == c.Move && (p.MoveStop == nil || p.MoveStop.Move != c.Move) {
		return a.stopLeftAnswered(p, c.Why)
	}
	if p.MoveStop == nil || p.MoveStop.Move != c.Move {
		return nil
	}
	if c.Why != "" {
		p.MoveStop.Failed = c.Why
		p.MoveStop.Watch, p.MoveStop.WatchSince = MoveWatchNone, time.Time{}
		if c.Why == MoveStopTermUnknown && moveStopCurrent(p) {
			p.MoveStop.Watch, p.MoveStop.WatchSince = MoveWatching, a.now
			a.emit(MoveConvWatchAsked{PaneID: p.ID, Move: c.Move})
		}
		a.emit(PaneChanged{p.ID})
		return nil
	}
	p.MoveStop = nil
	if moveOf(p, c.Move) {
		next := p.ContinueNext.clone()
		next.Ended = true
		p.ContinueNext = &next
		a.moveEndAnswered(p)
	}
	a.emit(PaneChanged{p.ID})
	ag := a.s.agentByPane(c.PaneID)
	if ag == nil {
		return nil
	}
	if !a.s.turnHeld(p, ag) {
		a.continueMayGo(p)
		return nil
	}
	return a.apply(AgentInterrupted{AgentID: ag.ID, Heard: true})
}

func (a *applier) moveGoesOnUnconfirmed(p *Pane) error {
	if moveOf(p, p.MoveStop.Move) {
		next := p.ContinueNext.clone()
		next.Unconfirmed = true
		p.ContinueNext = &next
	}
	return a.moveStopAnswered(MoveStopEnded{PaneID: p.ID, Move: p.MoveStop.Move})
}

func (a *applier) moveConvWatched(c MoveConvWatched) error {
	p := a.s.pane(c.PaneID)
	if p == nil {
		_, m := a.moveByID(c.Move)
		if m == nil || m.Agent == nil || m.Agent.Pane != c.PaneID || m.Agent.Stop == nil || m.Agent.Stop.Move != c.Move || m.Agent.Stop.Watch != MoveWatching {
			return nil
		}
		a.onHeld(m, func(p *Pane) {
			st := *p.MoveStop
			st.Watch, st.WatchSince = MoveWatchNone, time.Time{}
			p.MoveStop = &st
			a.closedStopSays(m, p, MoveStopTermUnknown)
		})
		return nil
	}
	st := p.MoveStop
	if st == nil || st.Move != c.Move || st.Failed != MoveStopTermUnknown || st.Watch != MoveWatching || !moveStopCurrent(p) {
		return nil
	}
	switch {
	case c.Down != "":
		st.Failed, st.Watch, st.WatchSince = c.Down, MoveWatchNone, time.Time{}
	case c.Written:
		st.Watch = MoveWatchWritten
	case c.Unread:
		st.Watch, st.WatchSince = MoveWatchNone, time.Time{}
	default:
		a.emit(MoveOnConversationsWord{PaneID: p.ID, Place: a.s.MoveStopPlace(p.ID)})
		return a.moveGoesOnUnconfirmed(p)
	}
	a.emit(PaneChanged{p.ID})
	return nil
}

func (a *applier) closedStopAnswered(c MoveStopEnded) {
	if i := slices.IndexFunc(a.s.StopsClosed, func(x ClosedStop) bool { return x.Pane == c.PaneID && x.Stop.Move == c.Move }); i >= 0 {
		if c.Why == "" {
			a.s.StopsClosed = slices.Delete(a.s.StopsClosed, i, i+1)
			return
		}
		a.s.StopsClosed[i].Stop.Silent = true
		return
	}
	_, m := a.moveByID(c.Move)
	if m == nil || m.Agent == nil || m.Agent.Pane != c.PaneID || m.Agent.Stop == nil || m.Agent.Stop.Move != c.Move {
		return
	}
	a.onHeld(m, func(p *Pane) {
		if c.Why != "" {
			st := *p.MoveStop
			st.Failed = c.Why
			p.MoveStop = &st
			a.closedStopSays(m, p, c.Why)
			return
		}
		p.MoveStop = nil
		if p.ContinueNext != nil && !p.ContinueNext.Starting {
			a.startContinue(p)
		}
	})
}

func moveOf(p *Pane, move ID) bool {
	return p.ContinueNext != nil && p.ContinueNext.ID == move && move != ""
}

func (a *applier) moveEndsItsProgramFirst(p *Pane, ag *Agent) bool {
	pc := p.ContinueNext
	if !pc.Moves || pc.Fork || pc.Along != "" || pc.Ended || !pc.Goes {
		return false
	}
	_, wt, _, ok := a.s.Pane(p.ID)
	if h := termHolder(wt, *p, nil); !ok || h.Term == "" && !h.Helper {
		return false
	}
	if p.StartError != "" && !p.StartErrorAttach || p.Starting.WaitsForSignIn() || p.RemEnvEnded || ag.Asleep || p.StopLeft != nil {
		return false
	}
	if pc.ID == "" {
		next := pc.clone()
		next.ID = a.s.newID("mv")
		p.ContinueNext = &next
		pc = p.ContinueNext
	}
	p.MoveStop = &MoveStop{Move: pc.ID, Since: a.now, Helper: helperEnds(wt, *p, nil)}
	a.moveEndBegins(p)
	a.emit(PaneChanged{p.ID})
	a.emit(MoveStopAsked{PaneID: p.ID})
	return true
}

func (a *applier) moveStopCancelled(p *Pane) {
	if p.MoveStop != nil {
		a.moveStopLeft(p, true)
	}
}

type StopLeft struct {
	Move      ID
	Since     time.Time
	Cancelled bool
	Silent    bool
	Why       string
	Place     string
	TakenUp   bool
}

func moveStopCurrent(p *Pane) bool {
	st := p.MoveStop
	return st != nil && (p.ContinueNext != nil && p.ContinueNext.ID == st.Move || p.MoveBegun != nil && p.MoveBegun.ID == st.Move)
}

func (a *applier) settleMoveStops() {
	for i := range a.s.Spaces {
		for j := range a.s.Spaces[i].Worktrees {
			for k := range a.s.Spaces[i].Worktrees[j].Tabs {
				panes := a.s.Spaces[i].Worktrees[j].Tabs[k].Panes
				for n := range panes {
					p := &panes[n]
					if p.MoveStop == nil || moveStopCurrent(p) {
						continue
					}
					a.moveStopLeft(p, false)
				}
			}
		}
	}
}

func (a *applier) moveStopLeft(p *Pane, cancelled bool) {
	if p.MoveStop.Held != "" {
		p.MoveStop = nil
		a.emit(PaneChanged{p.ID})
		return
	}
	st, place := *p.MoveStop, a.s.MoveStopPlace(p.ID)
	p.MoveStop = nil
	if st.Failed == MoveStopTermUnknown {
		p.StartError, p.StartErrorStopped = StoppedForLeftMoveWords(a.s.agentNameOfPaneOr(p.ID), cancelled), true
		a.emit(PaneChanged{p.ID})
		if ag := a.s.agentByPane(p.ID); ag != nil && ag.InTurn() {
			_ = a.apply(AgentInterrupted{AgentID: ag.ID, Heard: true})
		}
		return
	}
	p.StopLeft = &StopLeft{Move: st.Move, Since: st.Since, Cancelled: cancelled, Silent: st.Failed != "", Why: st.Failed, Place: place}
	a.sayStopLeft(p)
	a.emit(PaneChanged{p.ID})
}

func (a *applier) stopLeftAnswered(p *Pane, why string) error {
	left := p.StopLeft
	if why != "" {
		left.Silent = true
		a.sayStopLeft(p)
		a.emit(PaneChanged{p.ID})
		return nil
	}
	p.StopLeft = nil
	p.StartError, p.StartErrorStopped = StoppedForLeftMoveWords(a.s.agentNameOfPaneOr(p.ID), left.Cancelled), true
	a.emit(PaneChanged{p.ID})
	if ag := a.s.agentByPane(p.ID); ag != nil && ag.InTurn() {
		return a.apply(AgentInterrupted{AgentID: ag.ID, Heard: true})
	}
	return nil
}

func (a *applier) sayStopLeft(p *Pane) {
	words, startAgain := a.s.StopLeftWords(p.ID)
	p.StartError, p.StartErrorStopped = words, startAgain
}

func (s *State) StopLeftWords(paneID ID) (string, bool) {
	p := s.pane(paneID)
	if p == nil || p.StopLeft == nil {
		return "", false
	}
	place, agent := s.MoveStopPlace(paneID), s.agentNameOfPaneOr(paneID)
	if p.StopLeft.Silent {
		return MoveStopSays(place, agent, p.StopLeft.Why) + ". Start It Again takes it up where it is.", true
	}
	asked := "a move you cancelled"
	if !p.StopLeft.Cancelled {
		asked = "a move that didn't happen"
	}
	return "Waiting for " + place + " to end " + agent + "'s program (asked for " + asked + "). Start It Again comes here once it ended.", false
}

func (s *State) StoppedWordsWait(paneID ID) bool {
	p := s.pane(paneID)
	if p == nil || !p.StartErrorStopped || p.StopLeft != nil {
		return false
	}
	if pc := p.MoveBegun; pc != nil && pc.Moves {
		return true
	}
	return p.ContinueNext != nil && p.ContinueNext.Moves
}

func StoppedForLeftMoveWords(agent string, cancelled bool) string {
	asked := "a move you cancelled"
	if !cancelled {
		asked = "a move that didn't happen"
	}
	return agent + " was stopped for " + asked + ". Start It Again starts it here with this conversation."
}

func (s *State) agentNameOfPaneOr(paneID ID) string {
	return cmpOr(s.agentNameOfPane(paneID), string(AgentClaude))
}

func (s *State) MoveStopRefuses(paneID ID) string {
	return s.moveStopRefusesAs(paneID, s.agentNameOfPaneOr(paneID))
}

func (s *State) moveStopRefusesAs(paneID ID, agent string) string {
	p := s.pane(paneID)
	if p == nil || !moveStopCurrent(p) {
		return ""
	}
	if p.MoveStop.Held != "" {
		return MoveStopHeldWords(agent, p.MoveStop.Held) + ": Cancel on that move's toast"
	}
	if p.MoveStop.Failed == MoveStopTermUnknown {
		words := MoveStopTermUnknownWords(s.MoveStopPlace(paneID), agent)
		switch p.MoveStop.Watch {
		case MoveWatching:
			return words + ". " + MoveWatchingWords + " Cancel on the move's toast."
		case MoveWatchWritten:
			return words + ". " + strings.TrimSuffix(MoveWrittenWords, ".") + ": Move or Cancel on the move's toast."
		}
		return words + ": Move or Cancel on the move's toast."
	}
	if reason, ok := MoveStopStillRunsReason(p.MoveStop.Failed); ok {
		return MoveStopStillRunsWords(s.MoveStopPlace(paneID), agent, reason) + ": Try Again or Cancel on the move's toast."
	}
	if p.MoveStop.Failed != "" {
		return s.MoveStopPlace(paneID) + " hasn't said whether " + agent + "'s program ended: Try Again or Cancel on the move's toast."
	}
	to := p.ContinueNext
	if to == nil {
		to = p.MoveBegun
	}
	return s.MoveStopPlace(paneID) + " is ending " + agent + "'s program for its move to " + s.moveToName(*to) + ": Cancel on that move's toast"
}

func (p *Pane) stopLeftGone() {
	p.StopLeft = nil
	if p.StartErrorStopped {
		p.StartError, p.StartErrorStopped = "", false
	}
}

const HelperPlace = "Bento's daemon on this Mac"

func RunsOn(place string) string {
	if place == HelperPlace {
		return "in " + place
	}
	return "on " + place
}

func (s *State) MoveMayStillRun(paneID ID) bool {
	p := s.pane(paneID)
	return p != nil && p.StopLeft != nil && p.StopLeft.Silent
}

func (s *State) MoveMayStillRunWords(paneID ID, to, worktree string) string {
	if !s.MoveMayStillRun(paneID) {
		return ""
	}
	return s.agentNameOfPaneOr(paneID) + " may still run " + RunsOn(s.MoveStopPlace(paneID)) + ". The move ends its program there first, then it goes on on " + to + " with this conversation and its worktree, " + worktree + "."
}

func (s *State) MoveStopPlace(paneID ID) string {
	p := s.pane(paneID)
	if p == nil {
		return ThisMac
	}
	return s.MoveStopPlaceOf(paneID, p.MoveStop)
}

func (s *State) MoveStopPlaceOf(paneID ID, stop *MoveStop) string {
	_, wt, p, ok := s.Pane(paneID)
	if !ok {
		if stop != nil && stop.Helper {
			return HelperPlace
		}
		return ThisMac
	}
	if p.StopLeft != nil && p.StopLeft.Place != "" {
		return p.StopLeft.Place
	}
	if helperEnds(wt, p, stop) {
		return HelperPlace
	}
	return s.placeName(wt.RemEnv)
}

type TermHolder struct {
	RemEnv ID
	Term   string
	Helper bool
}

func (s *State) PaneTermHolder(paneID ID) TermHolder {
	_, wt, p, ok := s.Pane(paneID)
	if !ok {
		return TermHolder{}
	}
	return termHolder(wt, p, nil)
}

func termHolder(wt Worktree, p Pane, stop *MoveStop) TermHolder {
	if wt.RemEnv != "" {
		return TermHolder{RemEnv: wt.RemEnv, Term: p.RemEnvTerm}
	}
	return TermHolder{Helper: p.HelperTerm != "" || stop != nil && stop.Helper}
}

func helperEnds(wt Worktree, p Pane, stop *MoveStop) bool {
	return termHolder(wt, p, stop).Helper
}

func (s *State) moveToName(pc PendingContinue) string {
	if _, wt := s.worktree(pc.WorktreeID); wt != nil {
		return s.placeName(wt.RemEnv)
	}
	return ThisMac
}

func (s *State) CallBesideAsk(ag *Agent) string {
	if ag == nil || ag.Status != Blocked || len(ag.Calls) == 0 {
		return ""
	}
	waiting := ag.Waiting.Tool
	switch s.ownWaitKind(ag) {
	case WaitQuestion:
		waiting = "AskUserQuestion"
	case WaitPlan:
		waiting = "ExitPlanMode"
	}
	calls := slices.Clone(ag.Calls)
	i := slices.Index(calls, waiting)
	if i < 0 {
		i = len(calls) - 1
	}
	calls = slices.Delete(calls, i, i+1)
	if len(calls) == 0 {
		return ""
	}
	return calls[0]
}

func (s *State) StartRefused(paneID ID) string {
	p := s.pane(paneID)
	if p == nil {
		return ""
	}
	if why, kind := s.entryRefused(paneID, time.Time{}, ""); kind != refusesWaits && kind != refusesMayStillRun {
		return why
	}
	return ""
}

func (s *State) SignInStartRefused(paneID ID, now time.Time) string {
	if why, kind := s.entryRefused(paneID, now, ""); kind != refusesWaits {
		return why
	}
	return ""
}

func (s *State) WakeRefused(paneID ID) string {
	p := s.pane(paneID)
	if p == nil {
		return ""
	}
	for _, pc := range []*PendingContinue{p.ContinueNext, p.MoveBegun} {
		if pc != nil && pc.Moves && (pc.Starting || pc == p.MoveBegun) {
			agent, to := s.movingTo(paneID, *pc, "")
			return agent + " is moving to " + to + " now: type to it there."
		}
	}
	return cmp.Or(s.MoveRefusesRestart(paneID, time.Time{}), s.StartRefused(paneID))
}

func (s *State) movingNowWords(paneID ID, pc PendingContinue, who string) string {
	agent, to := s.movingTo(paneID, pc, who)
	return agent + " is moving to " + to + " now: it starts there once the move ends"
}

func (s *State) movingTo(paneID ID, pc PendingContinue, who string) (agent, to string) {
	agent, to = cmpOr(who, s.agentNameOfPaneOr(paneID)), s.placeName(pc.To)
	if _, wt := s.worktree(pc.WorktreeID); wt != nil {
		to = s.placeName(wt.RemEnv)
	}
	return agent, to
}

func (s *State) StopLeftRefusesStart(paneID ID) string {
	return s.stopLeftRefusesStartAs(paneID, s.agentNameOfPaneOr(paneID))
}

func (s *State) stopLeftRefusesStartAs(paneID ID, agent string) string {
	p := s.pane(paneID)
	if p == nil || p.StopLeft == nil || p.StopLeft.Silent {
		return ""
	}
	asked := "a move you cancelled"
	if !p.StopLeft.Cancelled {
		asked = "a move that didn't happen"
	}
	return s.MoveStopPlace(paneID) + " is still ending " + agent + "'s program (asked for " + asked + "): start it once it ended."
}

func (s *State) MoveJoinedWords(paneID ID) string {
	p := s.pane(paneID)
	if p == nil || p.JoinedFrom == "" {
		return ""
	}
	return s.agentNameOfPaneOr(paneID) + " was started from another Mac: the move ends its program " + RunsOn(s.MoveStopPlace(paneID)) + " for that Mac too."
}
