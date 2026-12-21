package app

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

func (a *App) moveInterrupt(now time.Time, panes []core.ID) {
	if a.holdForAheadOwn(panes, func() { a.moveInterrupt(a.now(), panes) }) {
		return
	}
	for _, pane := range panes {
		ag, ok := a.State.AgentForPane(pane)
		if !ok || !a.State.TurnHeld(pane) {
			continue
		}
		if a.State.MoveWaitOf(&ag).Row == core.MoveWaitsBackground {
			continue
		}
		move := a.moveOf(pane)
		a.moveEscAfterSize(pane, func(base convBase) { a.moveEscGo(pane, move, base) })
	}
}

func (a *App) moveOf(pane core.ID) core.ID {
	_, _, p, ok := a.State.Pane(pane)
	switch {
	case !ok:
		return ""
	case p.ContinueNext != nil && p.ContinueNext.Moves:
		return p.ContinueNext.ID
	case p.MoveBegun != nil && p.MoveBegun.Moves:
		return p.MoveBegun.ID
	}
	return ""
}

func (a *App) moveStillAsks(pane, move core.ID) bool {
	_, _, p, ok := a.State.Pane(pane)
	switch {
	case !ok:
		return false
	case move != "":
		return a.moveOf(pane) == move
	case p.MoveNow:
		return true
	case p.ContinueNext != nil && p.ContinueNext.Moves:
		return p.ContinueNext.Now
	case p.MoveBegun != nil && p.MoveBegun.Moves:
		return p.MoveBegun.Now
	}
	return false
}

func (a *App) moveEscGo(pane, move core.ID, base convBase) {
	now := a.now()
	ag, ok := a.State.AgentForPane(pane)
	if !ok || !a.State.TurnHeld(ag.PaneID) || !a.moveStillAsks(pane, move) {
		return
	}
	if why := a.interruptNotSent(pane); why != "" {
		a.apply(now, core.MoveEscNotSent{PaneID: pane, Why: why})
		return
	}
	a.moveEscFrom(now, pane, base)
}

type stoppedMove struct {
	to    string
	said  bool
	move  core.ID
	owner stopOwner
	held  remEnvPaneTerm
}

type stopOwner struct {
	remEnv     core.RemEnv
	remTerm    string
	helperTerm string
	late       chan string
	lateWanted chan struct{}
}

func (a *App) moveStopProcess(now time.Time, pane core.ID) {
	_, _, p, ok := a.State.MovePane(pane)
	if !ok || p.MoveStop == nil {
		return
	}
	if reads, reading := a.aheadOwnReads(pane); reading && p.MoveStop.Held == "" {
		a.apply(now, core.HoldMoveStop{PaneID: pane, Why: reads})
		a.holdForAheadOwn([]core.ID{pane}, func() {
			if _, _, p, ok := a.State.MovePane(pane); ok && p.MoveStop != nil && p.MoveStop.Held != "" {
				a.apply(a.now(), core.SendMoveStop{PaneID: pane})
				a.moveStopProcess(a.now(), pane)
			}
		})
		return
	}
	if p.MoveStop.Held != "" {
		a.apply(now, core.SendMoveStop{PaneID: pane})
	}
	move := p.MoveStop.Move
	if a.exportBeforeStop(pane, move, p.SessionID) {
		return
	}
	if a.stoppedForMove == nil {
		a.stoppedForMove = map[core.ID]*stoppedMove{}
	}
	st := a.stoppedForMove[pane]
	if st == nil || st.move != move {
		st = &stoppedMove{to: a.moveTargetName(pane), move: move, owner: a.stopOwnerOf(pane, p)}
		a.stoppedForMove[pane] = st
	}
	s, found := a.sessions.lookup(pane)
	st.owner.late, st.owner.lateWanted = nil, nil
	if _, held := a.remEnvsState().paneTerms[pane]; found && !held && st.owner.remTerm != "" {
		st.owner.late, st.owner.lateWanted = make(chan string, 1), make(chan struct{})
	}
	if found && s.live() {
		a.stillOf(pane)
	}
	if pt, ok := a.remEnvsState().paneTerms[pane]; ok && st.owner.remTerm != "" && pt.term == st.owner.remTerm {
		st.held = pt
		delete(a.remEnvsState().paneTerms, pane)
	}
	if st.owner.helperTerm != "" {
		a.helperRun.forget(pane)
		a.apply(now, core.SetPaneHelperTerm{PaneID: pane})
	}
	local := a.stopAgentProcessSays(pane)
	if !found {
		a.endHelperAgent(pane)
	}
	owner := st.owner
	place := a.State.MoveStopPlace(pane)
	asks := owner.remTerm != "" || owner.helperTerm != "" || place == core.ThisMac || p.StartErrorStopped
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), core.MoveStopAnswer)
		defer cancel()
		err := a.endOwned(ctx, owner, local)
		if err == nil && !asks {
			err = errNothingToAsk{place: place}
		}
		a.post(func() {
			var unknown errStopTermUnknown
			if err != nil && !errors.As(err, &unknown) {
				a.stopHoldsAgain(pane, move)
			}
			if err == nil {
				a.logWaitingMove(pane, "its program ended: "+place+" said so")
			} else {
				a.logWaitingMoveErr(pane, "ending its program: "+place+" didn't say it ended", errors.New(stopWhy(err)))
			}
			a.apply(a.now(), core.MoveStopEnded{PaneID: pane, Move: move, Why: stopWhy(err)})
		})
	})
}

type exportAtStop struct {
	move    core.ID
	session string
	done    bool
	data    json.RawMessage
}

func (a *App) exportBeforeStop(pane, move core.ID, session string) bool {
	if at, ok := a.exportsAtStop[pane]; ok && at.move == move {
		return !at.done
	}
	if !a.exportCarries(pane) {
		return false
	}
	s, ok := a.sessions.lookup(pane)
	if !ok {
		return false
	}
	exp, ok := s.codex.(agent.ConversationExporter)
	if !ok {
		return false
	}
	if a.exportsAtStop == nil {
		a.exportsAtStop = map[core.ID]exportAtStop{}
	}
	a.exportsAtStop[pane] = exportAtStop{move: move, session: session}
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), exportFetchWait)
		data, err := exp.ExportConversation(ctx)
		cancel()
		a.post(func() {
			at, ok := a.exportsAtStop[pane]
			if !ok || at.move != move {
				return
			}
			at.done = true
			if err == nil {
				at.data = data
			} else {
				a.logWaitingMoveErr(pane, "exporting its conversation before the end", err)
			}
			a.exportsAtStop[pane] = at
			if _, _, p, ok := a.State.MovePane(pane); ok && p.MoveStop != nil && p.MoveStop.Move == move {
				a.moveStopProcess(a.now(), pane)
			}
		})
	})
	return true
}

func (a *App) takenAtStop(pane core.ID, session string) json.RawMessage {
	at, ok := a.exportsAtStop[pane]
	if !ok || !at.done {
		return nil
	}
	delete(a.exportsAtStop, pane)
	if at.session != session {
		return nil
	}
	return at.data
}

func (a *App) stopHoldsAgain(pane, move core.ID) {
	st := a.stoppedForMove[pane]
	if st == nil || st.move != move {
		return
	}
	if _, _, _, ok := a.State.Pane(pane); !ok {
		return
	}
	held := st.held
	if held.term == "" && st.owner.remTerm != "" {
		held = remEnvPaneTerm{remEnv: st.owner.remEnv.ID, term: st.owner.remTerm}
	}
	if held.term != "" {
		if _, taken := a.remEnvsState().paneTerms[pane]; !taken {
			a.remEnvsState().paneTerms[pane] = held
		}
	}
	if st.owner.helperTerm != "" {
		a.helperRun.keep(pane, st.owner.helperTerm)
		a.apply(a.now(), core.SetPaneHelperTerm{PaneID: pane, Term: st.owner.helperTerm})
	}
}

func (a *App) stoppedPlace(pane core.ID, st *stoppedMove) string {
	return a.State.MoveStopPlaceOf(pane, &core.MoveStop{Helper: st.owner.helperTerm != ""})
}

func (a *App) stopOwnerOf(pane core.ID, p core.Pane) stopOwner {
	var o stopOwner
	if pt, ok := a.remEnvsState().paneTerms[pane]; ok {
		if h, ok := a.State.RemEnv(pt.remEnv); ok {
			o.remEnv, o.remTerm = h, pt.term
		}
	}
	if o.remTerm == "" && p.RemEnvTerm != "" && !p.StartErrorStopped {
		if h, ok := a.State.RemEnv(a.State.PaneTermHolder(pane).RemEnv); ok {
			o.remEnv, o.remTerm = h, p.RemEnvTerm
		}
	}
	a.helperRun.mu.Lock()
	o.helperTerm = cmpOr(a.helperRun.terms[pane], p.HelperTerm)
	a.helperRun.mu.Unlock()
	return o
}

func (a *App) endOwned(ctx context.Context, o stopOwner, local func() error) error {
	done := make(chan struct{})
	var localErr error
	crash.Go("app: ending a program for a move's Stop", func() {
		defer close(done)
		localErr = local()
	})
	select {
	case <-done:
	case <-ctx.Done():
		return ctx.Err()
	}
	if err := a.endOwner(ctx, o); err != nil {
		return err
	}
	return localErr
}

func (a *App) endOwner(ctx context.Context, o stopOwner) error {
	closed := func(api remenv.API, term, place string) error {
		err := api.CloseTerminal(ctx, term)
		if !errors.Is(err, remenv.ErrNoTerminal) {
			return err
		}
		listed, lerr := api.ListAgents(ctx)
		if lerr != nil {
			return lerr
		}
		for _, ag := range listed {
			if ag.TerminalID == term {
				return remenv.ErrStillRuns
			}
		}
		return errStopTermUnknown{place: place}
	}
	if o.remTerm != "" {
		if a.reachKnownDown(o.remEnv.ID) {
			return errors.New(o.remEnv.Name + " isn't reached")
		}
		api, release, err := a.remEnvAPI(o.remEnv)
		if err != nil {
			return err
		}
		err = closed(api, o.remTerm, o.remEnv.Name)
		var unknown errStopTermUnknown
		if errors.As(err, &unknown) && o.late != nil {
			select {
			case <-o.lateWanted:
			default:
				close(o.lateWanted)
			}
			select {
			case id := <-o.late:
				err = closed(api, id, o.remEnv.Name)
			case <-ctx.Done():
				err = ctx.Err()
			}
		}
		if err == nil && o.remEnv.Revision < remenvapi.CloseWaitsSince {
			err = olderLook(ctx, api, o.remTerm)
		}
		release()
		if err != nil {
			return err
		}
	}
	if o.helperTerm != "" && a.Helper != nil {
		api, release, err := a.helperAPI(ctx)
		if err != nil {
			return err
		}
		err = closed(api, o.helperTerm, core.ThisMac)
		if err == nil {
			if hello, herr := api.Hello(ctx); herr == nil && hello.Revision < remenvapi.CloseWaitsSince {
				err = olderLook(ctx, api, o.helperTerm)
			}
		}
		release()
		if err != nil {
			return err
		}
	}
	return nil
}

func olderLook(ctx context.Context, api remenv.API, term string) error {
	select {
	case <-time.After(olderCloseKill):
	case <-ctx.Done():
		return ctx.Err()
	}
	listed, err := api.ListAgents(ctx)
	if err != nil {
		return err
	}
	for _, ag := range listed {
		if ag.TerminalID == term {
			return remenv.ErrStillRuns
		}
	}
	return nil
}

const olderCloseKill = 3 * time.Second

type errNothingToAsk struct{ place string }

func (e errNothingToAsk) Error() string {
	return "no answer: nothing on this Mac can ask " + e.place + " to end it"
}

func stopWhy(err error) string {
	var unknown errStopTermUnknown
	switch {
	case err == nil:
		return ""
	case errors.As(err, &unknown):
		return core.MoveStopTermUnknown
	case errors.Is(err, context.DeadlineExceeded):
		return "no answer in " + core.MoveStopAnswer.String()
	case errors.Is(err, remenv.ErrStillRuns):
		reason := strings.TrimSpace(strings.TrimSuffix(strings.TrimSuffix(err.Error(), remenv.ErrStillRuns.Error()), ":"))
		return core.MoveStopStillRunsWhy(cmpOr(reason, "it didn't end when it was closed"))
	}
	return err.Error()
}

type errStopTermUnknown struct{ place string }

func (e errStopTermUnknown) Error() string {
	return e.place + " no longer knows the agent's terminal"
}

func (a *App) moveTargetName(pane core.ID) string {
	_, _, p, ok := a.State.Pane(pane)
	if !ok || p.ContinueNext == nil {
		return core.ThisMac
	}
	wt, ok := a.State.Worktree(p.ContinueNext.WorktreeID)
	if !ok {
		return core.ThisMac
	}
	return a.State.PlaceName(wt.RemEnv)
}

func StoppedForMoveWords(agent, to string) string {
	return agent + " was stopped for a move to " + to + ", which didn't complete. Your conversation is intact."
}

func StoppedForMoveBalloon(agent, from string) string {
	return core.StoppedForMoveBalloon(agent, from)
}

func (a *App) stoppedForMoveOver(now time.Time) {
	for pane, st := range a.stoppedForMove {
		_, _, p, ok := a.State.Pane(pane)
		if !ok {
			delete(a.stoppedForMove, pane)
			continue
		}
		if p.ContinueNext != nil || p.MoveStop != nil || p.StopLeft != nil && !p.StopLeft.Silent {
			continue
		}
		delete(a.stoppedForMove, pane)
		if s := a.sessions.get(pane); s != nil && s.live() {
			continue
		}
		if p.StopLeft != nil {
			continue
		}
		name, from := a.callerAgentName(pane), a.stoppedPlace(pane, st)
		if !p.StartErrorStopped {
			a.apply(now, core.SetPaneStart{PaneID: pane, Error: StoppedForMoveWords(name, st.to), StoppedForMove: true, At: now})
		}
		if !st.said {
			said := StoppedForMoveBalloon(name, from)
			a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Didn't move " + name, Body: said + ".", StoppedPane: pane, StoppedSaid: said}})
		}
	}
}

func (a *App) stoppedForMoveSays(n core.Notice, pane core.ID, from string) core.Notice {
	st := a.stoppedForMove[pane]
	if st == nil || st.said {
		return n
	}
	name, place := a.callerAgentName(pane), a.stoppedPlace(pane, st)
	sentence := StoppedForMoveBalloon(name, place)
	said := sentence + "."
	if body := strings.Replace(n.Body, name+" goes on on "+from+" as it was.", said, 1); body != n.Body {
		n.Body = body
	} else {
		n.Body = strings.TrimSpace(n.Body + " " + said)
	}
	st.said, n.StopSaid = true, true
	n.StoppedPane, n.StoppedSaid = pane, sentence
	return n
}

func MoveStopCutWords(agent, to, from string, st core.MoveStop) string {
	if st.Failed != "" {
		return "bento quit while " + agent + " moved to " + to + "; " + from + " hadn't said its program ended: nothing moved."
	}
	return "bento quit while " + agent + " moved to " + to + ", as " + from + " was ending its program: nothing moved."
}

func (a *App) moveStopCutOff(wtID, srcID core.ID, made bool, head string, st core.MoveStop, agent, from, to string, again core.Command) {
	a.cleanMoveTarget(wtID, srcID, made, head, core.DidntRunMove, func(c cleaned) {
		n := core.Notice{Title: core.MoveFailedTitle(agent, to, true), Body: c.said(MoveStopCutWords(agent, to, from, st))}
		n = c.shows(n, wtID)
		if again != nil {
			n.Actions = []core.NoticeAction{{Label: "Move Again", Cmd: again}}
		}
		a.apply(a.now(), core.AddNotice{Notice: n})
	})
}

func (a *App) moveWaitsOn(pane core.ID) bool {
	_, _, p, ok := a.State.Pane(pane)
	return ok && p.ContinueNext != nil && p.ContinueNext.Moves
}

func (a *App) moveTryLink(pane core.ID) {
	_, wt, _, ok := a.State.Pane(pane)
	if !ok {
		return
	}
	h, ok := a.State.RemEnv(wt.RemEnv)
	if !ok {
		return
	}
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, _, release, err := a.remEnvAPIFresh(ctx, h)
		if err == nil {
			release()
		}
		a.post(func() {
			_, _, p, ok := a.State.Pane(pane)
			if err != nil || !ok || !p.RemEnvLinkDown {
				return
			}
			a.apply(a.now(), core.SetPaneRemEnvLink{PaneID: pane})
		})
	})
}

func (a *App) moveCutNotice(n core.Notice, pane core.ID, to, from string) core.Notice {
	ag, ok := a.State.AgentForPane(pane)
	if !ok {
		return n
	}
	n = a.stoppedForMoveSays(n, pane, from)
	if !n.StopSaid {
		n.Body += " " + core.MoveCutWords
	}
	n.Actions = append(n.Actions, core.NoticeAction{Label: "Continue Its Turn", Cmd: core.GoOnAfterMove{AgentID: ag.ID, To: to, From: from}})
	return n
}

func (a *App) moveNowOver(now time.Time, panes []core.ID, to core.ID, why error, said core.ID) {
	a.moveEscsOver(now, panes)
	for _, pane := range panes {
		cut := a.State.MoveTurnCut(pane)
		_ = a.Dispatch(now, core.MoveNowOver{PaneID: pane})
		if cut && pane != said && why != nil {
			a.moveCutAlone(now, pane, to, why)
		}
	}
}

func (a *App) moveEscsOver(now time.Time, panes []core.ID) {
	for _, pane := range panes {
		if _, sent := a.moveEscs[pane]; !sent {
			continue
		}
		delete(a.moveEscs, pane)
		if ag, ok := a.State.AgentForPane(pane); ok && ag.InTurn() {
			a.apply(now, core.AgentInterrupted{AgentID: ag.ID})
		}
	}
}

func (a *App) moveCutAlone(now time.Time, pane, to core.ID, why error) {
	if _, ok := a.State.AgentForPane(pane); !ok {
		return
	}
	name, from := a.callerAgentName(pane), a.State.PlaceName(a.placeOfPane(pane))
	n := core.Notice{Title: core.MoveFailedTitle(name, a.State.PlaceName(to), true),
		Body: sentenceCase(strings.TrimSuffix(said.Of(why), ".")) + ". " + name + " goes on on " + from + " as it was."}
	a.apply(now, core.AddNotice{Notice: a.moveCutNotice(n, pane, a.State.PlaceName(to), from)})
}

func (a *App) remEnvCopyOfMove(pane core.ID, fresh bool) (core.RemEnv, remEnvCopy, bool) {
	if !fresh && !a.exportCarries(pane) {
		return a.remEnvCopyOf(pane)
	}
	_, wt, _, ok := a.State.Pane(pane)
	if !ok {
		return core.RemEnv{}, remEnvCopy{}, false
	}
	h, ok := a.State.RemEnv(wt.RemEnv)
	return h, remEnvCopy{remEnv: h.ID}, ok
}

func (a *App) linkDown(pane core.ID) bool {
	_, _, p, ok := a.State.Pane(pane)
	return ok && p.RemEnvLinkDown
}

func MoveGrantWords(to string) string { return "Waits for your answer on " + to }

func (a *App) placeOfPane(pane core.ID) core.ID {
	_, wt, _, _ := a.State.Pane(pane)
	return wt.RemEnv
}
