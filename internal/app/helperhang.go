package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/helper"
)

const (
	helperAnswerWait = 5 * time.Second
	helperAskEvery   = 10 * time.Second
	helperEndWait    = 20 * time.Second
)

const (
	helperSilentEvent   = "doesn't answer"
	helperAnswersEvent  = "answers again"
	helperEndedEvent    = "ended by hand"
	helperDidntEndEvent = "didn't end"
	helperUnreachable   = "couldn't be reached"
)

var errHelperSilent = fmt.Errorf("%w: bento asks it again every %s", helper.ErrNoAnswer, helperAskEvery)

type helperHang struct {
	mu       sync.Mutex
	checking chan struct{}
	verdict  bool
	nextAsk  time.Time
	asking   bool
	screens  map[core.ID]bool
	said     []core.ID
}

func (a *App) helperAnswers() bool {
	ctx, cancel := context.WithTimeout(context.Background(), helperAnswerWait)
	defer cancel()
	return !errors.Is(a.Helper.Answers(ctx), helper.ErrNoAnswer)
}

func (a *App) helperDoesntAnswer(why string) bool {
	if a.Helper == nil {
		return false
	}
	h := &a.helperRun
	if h.silent.Load() {
		return true
	}
	hg := &h.hang
	hg.mu.Lock()
	if c := hg.checking; c != nil {
		hg.mu.Unlock()
		<-c
		hg.mu.Lock()
		defer hg.mu.Unlock()
		return hg.verdict
	}
	c := make(chan struct{})
	hg.checking = c
	hg.mu.Unlock()
	silent := !a.helperAnswers()
	if silent {
		h.silent.Store(true)
		a.post(func() { a.helperWentSilent(why) })
	}
	hg.mu.Lock()
	hg.verdict, hg.checking = silent, nil
	hg.mu.Unlock()
	close(c)
	return silent
}

func (a *App) keptHere() []core.Pane {
	var out []core.Pane
	for _, p := range a.State.KeptPanes() {
		if _, wt, _, ok := a.State.Pane(p.ID); ok && wt.RemEnv != "" {
			continue
		}
		out = append(out, p)
	}
	return out
}

func (a *App) helperWentSilent(why string) {
	if a.State.HelperSilent != nil || !a.helperRun.silent.Load() {
		return
	}
	now := a.now()
	kept := a.keptHere()
	a.logHelper(helperEvent{Event: helperSilentEvent, Why: why, Count: len(kept)})
	a.apply(now, core.SetHelperSilent{On: true})
	for _, p := range kept {
		a.quietKept(now, p.ID)
	}
	a.helperRun.hang.nextAsk = now.Add(helperAskEvery)
}

func (a *App) quietKept(now time.Time, paneID core.ID) {
	p, ok := a.anyPane(paneID)
	if !ok || p.HelperTerm == "" {
		return
	}
	a.stillOf(paneID)
	if _, ok := a.sessions.lookup(paneID); ok {
		a.closeSession(paneID)
	}
	a.unqueue(paneID)
	a.endStart(now, paneID)
	_, agent := a.State.AgentForPane(paneID)
	a.apply(now, core.SetPaneStart{PaneID: paneID, Error: core.HelperWaitingWords(agent && p.Kind == core.PaneAgent), Attach: true, At: now})
}

func (a *App) helperSilentEnd(paneID core.ID) bool {
	if !a.helperRun.silent.Load() || a.State.HelperSilent != nil {
		return false
	}
	p, ok := a.anyPane(paneID)
	if !ok || p.HelperTerm == "" {
		return false
	}
	if _, wt, _, ok := a.State.Pane(paneID); ok && wt.RemEnv != "" {
		return false
	}
	return true
}

func (a *App) tickHelperSilent(now time.Time) {
	hg := &a.helperRun.hang
	hg.mu.Lock()
	said := hg.said
	hg.said = nil
	hg.mu.Unlock()
	for _, pane := range said {
		if _, ok := a.State.AgentForPane(pane); ok {
			a.apply(now, core.AgentResumedInBento{PaneID: pane, Why: core.InBentoMeanwhile, New: true})
		}
	}
	hs := a.State.HelperSilent
	if hs == nil || hs.Ending || hg.asking || now.Before(hg.nextAsk) {
		return
	}
	hg.asking = true
	a.background(func() {
		answers := a.helperAnswers()
		a.post(func() {
			hg.asking = false
			a.helperAsked(answers)
		})
	})
}

func (a *App) helperSilentWake() (time.Time, bool) {
	hs := a.State.HelperSilent
	if hs == nil || hs.Ending || a.helperRun.hang.asking {
		return time.Time{}, false
	}
	return a.helperRun.hang.nextAsk, true
}

func (a *App) helperAsked(answers bool) {
	hs := a.State.HelperSilent
	if hs == nil || hs.Ending {
		return
	}
	now := a.now()
	if !answers {
		a.helperRun.hang.nextAsk = now.Add(helperAskEvery)
		if hs.Trying {
			a.apply(now, core.SetHelperSilent{On: true, DidntEnd: hs.DidntEnd, PID: hs.PID})
		}
		return
	}
	a.helperAnswersAgain(now)
}

func (a *App) helperAnswersAgain(now time.Time) {
	hs := a.State.HelperSilent
	if hs == nil {
		return
	}
	a.helperRun.silent.Store(false)
	a.logHelper(helperEvent{Event: helperAnswersEvent, Why: "after " + now.Sub(hs.Since).Round(time.Second).String()})
	a.apply(now, core.SetHelperSilent{})
	for _, p := range a.keptHere() {
		if !p.StartErrorAttach {
			continue
		}
		if p.Kind == core.PaneAgent {
			a.startAgent(now, p.ID, true)
			continue
		}
		a.apply(now, core.SetPaneStart{PaneID: p.ID, At: now, Attach: true})
	}
}

func (a *App) handleHelperSilent(e core.Event) {
	switch e.(type) {
	case core.HelperRetryAsked:
		a.helperRun.hang.nextAsk = a.now()
	case core.HelperEndAsked:
		a.endSilentHelper()
	}
}

func (a *App) endSilentHelper() {
	if a.Helper == nil {
		return
	}
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), helperEndWait)
		err := a.Helper.End(ctx)
		cancel()
		if err == nil {
			a.closeHelper()
		}
		a.post(func() { a.helperEnded(err) })
	})
}

func (a *App) helperEnded(err error) {
	now := a.now()
	if err != nil {
		var didnt helper.DidntEnd
		errors.As(err, &didnt)
		a.logHelper(helperEvent{Event: helperDidntEndEvent, PID: didnt.PID, Why: err.Error()})
		if a.State.HelperSilent != nil {
			a.apply(now, core.SetHelperSilent{On: true, DidntEnd: true, PID: didnt.PID})
			a.helperRun.hang.nextAsk = now.Add(helperAskEvery)
		}
		return
	}
	kept := a.keptHere()
	agents, shells := a.State.HelperKeeps()
	a.logHelper(helperEvent{Event: helperEndedEvent, Count: len(kept), Why: fmt.Sprintf("%d agents and %d shell tabs ended with it", agents, shells)})
	a.helperRun.silent.Store(false)
	a.apply(now, core.SetHelperSilent{})
	var cut []core.ID
	for _, p := range kept {
		a.helperRun.forget(p.ID)
		a.apply(now, core.SetPaneStart{PaneID: p.ID, At: now})
		a.apply(now, core.SetPaneHelperTerm{PaneID: p.ID})
		if _, ok := a.sessions.lookup(p.ID); ok {
			a.closeSession(p.ID)
		}
		a.dropKeptContainer(p.ID)
		if _, ok := a.State.AgentForPane(p.ID); !ok || p.Kind != core.PaneAgent {
			continue
		}
		if _, ok := a.boot.stills[p.ID]; !ok && a.NewEmulator != nil {
			a.makeStill(p.ID, nil)
		}
		cut = append(cut, p.ID)
	}
	if len(cut) > 0 {
		a.apply(now, core.HelperStopped{PaneIDs: cut})
	}
}

func (a *App) startsInBento(pane core.ID) bool {
	h := &a.helperRun
	if h.startsInBento(pane) {
		return true
	}
	if !h.silent.Load() {
		return false
	}
	h.startInBento(pane)
	h.hang.mu.Lock()
	h.hang.said = append(h.hang.said, pane)
	h.hang.mu.Unlock()
	return true
}

func (a *App) helperSaid(pane core.ID, plain string, err error) string {
	if errors.Is(err, helper.ErrNotOwn) {
		return err.Error()
	}
	a.logHelper(helperEvent{Event: helperUnreachable, Pane: pane, Why: err.Error()})
	if errors.Is(err, errLeftHelper) {
		return err.Error()
	}
	if errors.Is(err, helper.ErrNotRunning) {
		return plain
	}
	if a.helperDoesntAnswer(err.Error()) {
		return "Bento's daemon doesn't answer."
	}
	return plain
}

func (a *App) keptScreenPastItsLimit(id core.ID) {
	hg := &a.helperRun.hang
	if hg.screens[id] {
		return
	}
	if hg.screens == nil {
		hg.screens = map[core.ID]bool{}
	}
	hg.screens[id] = true
	a.logHelper(helperEvent{Event: helperAttachFailed, Pane: id, Why: "no screen came through the helper"})
	a.background(func() {
		silent := a.helperDoesntAnswer("no screen came through Bento's daemon for " + string(id))
		a.post(func() {
			delete(hg.screens, id)
			if !silent {
				a.keptAttachStopped(id, keptNoScreen)
			}
		})
	})
}

const (
	helperTryAction    = "try_helper"
	helperEndAction    = "end_helper"
	helperUpdateAction = "update_helper"
)

func helperAction(action string) bool {
	return action == helperTryAction || action == helperEndAction || action == helperUpdateAction
}

func (a *App) helperActionRow(sc toolScope, row core.ApprovalItem, p map[string]string) (core.ApprovalItem, error) {
	if p["action"] == helperUpdateAction {
		return a.helperUpdateRow(sc, row, p)
	}
	if a.State.HelperSilent == nil {
		return row, errors.New("Bento's daemon is responding; nothing to retry or end")
	}
	p["agent"] = ""
	if ag, ok := a.State.AgentForPane(sc.pane); ok {
		p["agent"] = string(ag.ID)
	}
	agents, shells := a.State.HelperKeeps()
	if p["action"] == helperTryAction {
		row.Title, row.Verb, row.Detail = "Ask Bento's daemon again", "Try Again", core.HelperSilentBody(agents, shells)
		return row, nil
	}
	working := 0
	var names []string
	for _, ag := range a.State.KeptAgents() {
		if ag.Status == core.Working || ag.Status == core.Blocked {
			working++
		}
		_, wt := a.whereIs(ag)
		names = append(names, a.tabTitle(ag.TabID)+" in "+wt.DisplayName())
	}
	row.Title = strings.TrimSuffix(core.EndHelperTitle(agents, shells), "?")
	row.Verb = core.EndHelperLabel(agents, shells)
	row.Detail = core.EndHelperMessage(agents, shells, working, a.State.Settings.AfterRestart)
	if len(names) > 0 {
		row.Detail += " The agents: " + strings.Join(names, ", ") + "."
	}
	return row, nil
}
