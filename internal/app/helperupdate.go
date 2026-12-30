package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/helper"
)

const updateHelperWait = 2 * time.Minute

func (a *App) updateHelper(ctx context.Context) {
	h := &a.helperRun
	if h.updateAsked {
		return
	}
	h.updateAsked = true
	ctx, cancel := context.WithTimeout(ctx, updateHelperWait)
	defer cancel()
	h.mu.Lock()
	busy := h.busyAtStart
	h.mu.Unlock()
	up, err := a.Helper.Update(ctx, busy)
	a.logHelper(helperEvent{Event: helperUpdateAsked, From: up.From, To: up.To, Why: helperUpdateOutcome(busy, up, err)})
	a.helperUpdated(ctx, up, err)
}

func helperUpdateOutcome(busy bool, up helper.Updated, err error) string {
	asked := "asked with no agent working"
	if busy {
		asked = "asked with agents working"
	}
	switch {
	case err != nil:
		return asked + ": " + err.Error()
	case up.Handed:
		return asked + ": handed over"
	case up.From == "":
		return asked + ": nothing to do (none runs, or it runs this build)"
	}
	if up.Stays != "" {
		return asked + ": it stays at the place it runs from: " + up.Stays
	}
	return asked + ": nothing done"
}

func (a *App) helperUpdated(ctx context.Context, up helper.Updated, err error) {
	h := &a.helperRun
	if errors.Is(err, helper.ErrWaitsForIdle) {
		a.logHelper(helperEvent{Event: helperCantHand, From: up.From, Why: "waits for its agents to be idle: it would cut their answers"})
		h.mu.Lock()
		h.handOverWhenIdle = true
		h.mu.Unlock()
		return
	}
	var cant helper.CantHandOver
	if !errors.As(err, &cant) {
		if err == nil && up.Handed {
			a.Analytics.CountBy(analytics.Bento, func(u *reportpb.Usage) { u.KeepRunning.HelperUpdated.HandedOver++ })
			a.logHelper(helperEvent{Event: helperHandedOver, From: up.From, To: up.To})
		}
		if err != nil {
			a.logHelper(helperEvent{Event: helperCantHand, From: up.From, Why: err.Error()})
		}
		a.post(a.helperWaitsDone)
		return
	}
	h.mu.Lock()
	kept := h.keptAtStart
	h.mu.Unlock()
	if kept == [2]int{} {
		n, known := a.helperKeeps(ctx)
		if !known {
			return
		}
		kept[0] = n
	}
	if kept == [2]int{} {
		a.logHelper(helperEvent{Event: helperReplaced, From: cant.From, To: cant.To, Why: "it can't hand over (" + cant.Why + ") and keeps nothing"})
		if err := a.Helper.Replace(ctx); err != nil {
			a.Analytics.Error(analytics.WithActor(context.Background(), analytics.Bento), analytics.WrapFailure(err, func(u *reportpb.Usage) { u.KeepRunning.HelperUpdated.Failed++ }))
			a.post(func() { a.helperReplaceFailed(err) })
			return
		}
		a.Analytics.CountBy(analytics.Bento, func(u *reportpb.Usage) { u.KeepRunning.HelperUpdated.Replaced++ })
		a.post(a.helperWaitsDone)
		return
	}
	h.mu.Lock()
	h.keptAtStart = kept
	h.mu.Unlock()
	a.logHelper(helperEvent{Event: helperCantHand, From: cant.From, To: cant.To, Why: cant.Why + "; the balloon asks", Count: kept[0] + kept[1]})
	a.Analytics.CountBy(analytics.Bento, func(u *reportpb.Usage) { u.KeepRunning.HelperUpdated.CantHandOver++ })
	a.post(func() { a.helperCantHandOver(cant) })
}

var errCountedOnly = errors.New("counted what Bento's daemon keeps")

func (a *App) helperKeeps(ctx context.Context) (n int, known bool) {
	kept, known := a.helperKept(ctx)
	return len(kept), known
}

func (a *App) helperKept(ctx context.Context) (kept map[string]agent.Kept, known bool) {
	kept, err := a.helperKeptWhy(ctx)
	return kept, err == nil
}

func (a *App) helperKeptWhy(ctx context.Context) (map[string]agent.Kept, error) {
	addr := ""
	if a.hooks != nil {
		addr = a.hooks.Addr()
	}
	kept := map[string]agent.Kept{}
	_, err := a.Helper.AttachRelay(ctx, addr, func(o helper.Opened) error {
		for term, b := range o.Kept {
			var w agent.Kept
			if json.Unmarshal(b, &w) == nil {
				kept[term] = w
			}
		}
		return errCountedOnly
	})
	if errors.Is(err, errCountedOnly) {
		return kept, nil
	}
	if err == nil {
		err = errors.New("Bento's daemon took the attach without saying what it keeps")
	}
	return kept, err
}

func (a *App) findKept() {
	if a.Helper == nil {
		return
	}
	type answer struct {
		kept map[string]agent.Kept
		err  error
	}
	got := make(chan answer, 1)
	ctx, cancel := context.WithTimeout(context.Background(), findKeptWait)
	crash.Go("asking Bento's daemon what it keeps", func() {
		defer cancel()
		kept, err := a.helperKeptWhy(ctx)
		got <- answer{kept, err}
	})
	var ans answer
	limit := time.NewTimer(findKeptWait)
	defer limit.Stop()
	select {
	case ans = <-got:
	case <-limit.C:
		ans.err = fmt.Errorf("%w: it said nothing of what it keeps in %s", helper.ErrNoAnswer, findKeptWait)
	}
	if errors.Is(ans.err, helper.ErrNoAnswer) {
		why := "Bento's start asked what it keeps: " + ans.err.Error()
		a.background(func() { a.helperDoesntAnswer(why) })
		return
	}
	if ans.err != nil {
		return
	}
	held := map[string]bool{}
	for _, p := range a.State.KeptPanes() {
		held[p.HelperTerm] = true
	}
	for term, w := range ans.kept {
		_, _, p, ok := a.State.Pane(w.Pane)
		if !ok || held[term] || p.HelperTerm != "" {
			continue
		}
		a.apply(a.now(), core.SetPaneHelperTerm{PaneID: w.Pane, Term: term})
		a.logHelper(helperEvent{Event: helperGivenBack, Pane: w.Pane, Term: term, Why: "the state had lost it; the helper keeps it"})
		held[term] = true
	}
}

const findKeptWait = 2 * time.Second

func (a *App) helperReplaceFailed(err error) {
	a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "bento couldn't replace its daemon", Body: errSentence(err)}})
}

func (a *App) helperCantHandOver(cant helper.CantHandOver) {
	a.helperRun.mu.Lock()
	agents, shells := a.helperRun.keptAtStart[0], a.helperRun.keptAtStart[1]
	a.helperRun.mu.Unlock()
	if agents == 0 {
		return
	}
	if a.State.HelperWaits != "" {
		a.helperRun.mu.Lock()
		a.helperRun.whenIdle = true
		a.helperRun.mu.Unlock()
		a.tickHelperUpdate()
		return
	}
	a.helperRun.cant = &cant
	n := core.HelperUpdateNotice(helper.BuildName(cant.To), helper.BuildName(cant.From), agents, shells, a.keptEnds())
	if came := a.helperRun.came; came != nil {
		a.helperRun.came = nil
		if came.Late {
			n.WasDue = came.Due
		}
	} else if _, put := a.State.ReminderOf(core.RemindHelperUpdate, ""); put {
		return
	}
	a.apply(a.now(), core.AddNotice{Notice: n})
}

func (a *App) helperReminderCame(r core.Reminder) {
	agents, shells := a.keptNow()
	var n core.Notice
	switch cant := a.helperRun.cant; {
	case cant != nil:
		n = core.HelperUpdateNotice(helper.BuildName(cant.To), helper.BuildName(cant.From), agents, shells, a.keptEnds())
	case a.helperRun.otherWire:
		if agents+shells == 0 {
			return
		}
		n = core.HelperUpdateNotice("bento", "", agents, shells, a.keptEnds())
	default:
		a.helperRun.came = &r
		return
	}
	if r.Late {
		n.WasDue = r.Due
	}
	a.apply(a.now(), core.AddNotice{Notice: n})
}

func (a *App) helperWaitsDone() {
	a.helperRun.cant, a.helperRun.came, a.helperRun.otherWire = nil, nil, false
	_, put := a.State.ReminderOf(core.RemindHelperUpdate, "")
	if a.State.HelperWaits != "" || put {
		a.apply(a.now(), core.HelperWaitsDone{})
	}
}

func (a *App) keptEnds() []string {
	return a.State.UpdateEffectOf("", core.MacVersion, core.MacVersion, nil, false).Ends()
}

func (a *App) helperOfOtherWire() {
	a.helperRun.otherWire = true
	for _, n := range a.State.Notices {
		if n.Kind == core.HelperUpdateKind {
			return
		}
	}
	if _, put := a.State.ReminderOf(core.RemindHelperUpdate, ""); put {
		return
	}
	agents, shells := a.keptNow()
	if agents+shells == 0 {
		return
	}
	a.apply(a.now(), core.AddNotice{Notice: core.HelperUpdateNotice("bento", "", agents, shells, a.keptEnds())})
}

func (a *App) keptNow() (agents, shells int) {
	for _, p := range a.State.KeptPanes() {
		if _, ok := a.State.AgentForPane(p.ID); ok {
			agents++
		} else {
			shells++
		}
	}
	return agents, shells
}

func (a *App) noteKeptAtStart() {
	var n [2]int
	n[0], n[1] = a.keptNow()
	busy := a.keptAgentWorks()
	a.helperRun.mu.Lock()
	a.helperRun.keptAtStart, a.helperRun.busyAtStart = n, busy
	a.helperRun.mu.Unlock()
}

func (a *App) keptAgentWorks() bool {
	for _, p := range a.State.KeptPanes() {
		if ag, ok := a.State.AgentForPane(p.ID); ok && ag.Status == core.Working {
			return true
		}
	}
	return false
}

func (a *App) handleHelperUpdate(e core.Event) {
	if c, ok := e.(core.ReminderCame); ok && c.Reminder.Kind == core.RemindHelperUpdate {
		a.helperReminderCame(c.Reminder)
		return
	}
	ev, ok := e.(core.HelperUpdateAsked)
	if !ok {
		return
	}
	a.dismissHelperUpdate()
	if ev.WhenIdle {
		a.Analytics.CountBy(analytics.You, func(u *reportpb.Usage) { u.KeepRunning.UpdateAnswered.WhenIdle++ })
		a.helperRun.mu.Lock()
		a.helperRun.whenIdle = true
		a.helperRun.mu.Unlock()
		a.tickHelperUpdate()
		return
	}
	a.Analytics.CountBy(analytics.You, func(u *reportpb.Usage) { u.KeepRunning.UpdateAnswered.EndAgentsAndUpdate++ })
	a.helperRun.mu.Lock()
	a.helperRun.whenIdle = false
	a.helperRun.mu.Unlock()
	a.replaceHelper()
}

func (a *App) dismissHelperUpdate() {
	for _, n := range a.State.Notices {
		if n.Kind == core.HelperUpdateKind {
			a.apply(a.now(), core.DismissNotice{ID: n.ID})
		}
	}
}

func (a *App) tickHelperUpdate() {
	h := &a.helperRun
	h.mu.Lock()
	waiting, handOver := h.whenIdle, h.handOverWhenIdle
	h.mu.Unlock()
	if !waiting && !handOver {
		return
	}
	if handOver && a.keptAgentWorks() {
		return
	}
	if waiting && !handOver && a.keptAgentWorksOrWaits() {
		return
	}
	h.mu.Lock()
	h.whenIdle, h.handOverWhenIdle = false, false
	h.mu.Unlock()
	if handOver {
		a.handOverHelperNow()
		return
	}
	a.helperWaitsDone()
	a.replaceHelper()
}

func (a *App) keptAgentWorksOrWaits() bool {
	for _, p := range a.State.KeptPanes() {
		if ag, ok := a.State.AgentForPane(p.ID); ok && (ag.Status == core.Working || ag.Status == core.Blocked) {
			return true
		}
	}
	return false
}

func (a *App) handOverHelperNow() {
	h := &a.helperRun
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), updateHelperWait)
		defer cancel()
		h.dialMu.Lock()
		up, err := a.Helper.Update(ctx, false)
		h.dialMu.Unlock()
		a.logHelper(helperEvent{Event: helperUpdateAsked, From: up.From, To: up.To, Why: "once its agents were idle, " + helperUpdateOutcome(false, up, err)})
		a.helperUpdated(ctx, up, err)
		if err == nil && up.Handed {
			if _, release, err := a.helperAPI(ctx); err == nil {
				release()
			}
		}
	})
}

func (a *App) replaceHelper() {
	h := &a.helperRun
	var shells []core.ID
	h.mu.Lock()
	if h.updated == nil {
		h.updated = map[core.ID]bool{}
	}
	for _, p := range a.State.KeptPanes() {
		h.updated[p.ID] = true
		if p.Kind == core.PaneShell {
			shells = append(shells, p.ID)
		}
	}
	h.mu.Unlock()
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		h.dialMu.Lock()
		defer h.dialMu.Unlock()
		a.closeHelper()
		err := a.Helper.Replace(ctx)
		a.post(func() { a.helperReplaced(shells, err) })
	})
}

func (a *App) helperReplaced(shells []core.ID, err error) {
	if err != nil {
		a.helperReplaceFailed(err)
	} else {
		a.helperWaitsDone()
	}
	var again []core.ID
	for _, id := range shells {
		a.helperRun.takeUpdated(id)
		if s, ok := a.sessions.lookup(id); err != nil && (!ok || !s.exited) {
			continue
		}
		a.helperRun.forget(id)
		again = append(again, id)
	}
	if len(again) > 0 {
		a.apply(a.now(), core.RestartUpdatedShells{PaneIDs: again})
	}
}

func (a *App) helperUpdateDue() bool {
	return a.helperRun.cant != nil || a.helperRun.otherWire || a.State.HelperWaits != ""
}

func (a *App) helperUpdateRow(sc toolScope, row core.ApprovalItem, p map[string]string) (core.ApprovalItem, error) {
	if !a.helperUpdateDue() {
		return row, errors.New("Bento's daemon has no update that waits")
	}
	p["agent"] = ""
	if ag, ok := a.State.AgentForPane(sc.pane); ok {
		p["agent"] = string(ag.ID)
	}
	row.Title, row.Verb = strings.TrimSuffix(core.UpdateHelperTitle, " now?"), "Update Now"
	row.Detail = core.UpdateHelperMessage
	for _, r := range a.State.UpdateHelperSheet() {
		row.Detail += " " + r.Title + ": " + strings.ToLower(r.Line[:1]) + r.Line[1:]
	}
	return row, nil
}
