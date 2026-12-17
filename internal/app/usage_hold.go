package app

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/modelroute"
	"github.com/ThreeDotsLabs/bento/internal/notify"
)

const holdPingEvery = 10 * time.Second

const holdRetryAfter = 3600

const holdTickEvery = time.Second

var anthropicPing = []byte("event: ping\ndata: {\"type\": \"ping\"}\n\n")

var responsesPing = []byte(": ping\n\n")

type holdGates struct {
	mu     sync.Mutex
	panes  map[core.ID]*holdGate
	ticked time.Time
}

type holdGate struct {
	sentence string
	open     chan struct{}
	gaveUp   bool
	until    time.Time
	ended    string
}

func (h *holdGates) set(pane core.ID, wait bool, sentence string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	g := h.panes[pane]
	switch {
	case wait && g != nil:
		g.sentence = sentence
	case wait:
		if h.panes == nil {
			h.panes = map[core.ID]*holdGate{}
		}
		h.panes[pane] = &holdGate{sentence: sentence, open: make(chan struct{})}
	case g != nil:
		close(g.open)
		delete(h.panes, pane)
	}
}

func (h *holdGates) setEnd(pane core.ID, until time.Time, ended string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if g := h.panes[pane]; g != nil {
		g.until, g.ended = until, ended
	}
}

func (h *holdGates) end(pane core.ID, start time.Time) (until time.Time, ended string, ok bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	g := h.panes[pane]
	if g == nil || g.ended == "" {
		return time.Time{}, "", false
	}
	if g.until.IsZero() {
		return start.Add(core.HoldWaitFor), g.ended, true
	}
	return g.until, g.ended, true
}

func (h *holdGates) of(pane core.ID) (sentence string, open <-chan struct{}, gaveUp, held bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	g := h.panes[pane]
	if g == nil {
		return "", nil, false, false
	}
	return g.sentence, g.open, g.gaveUp, true
}

func (h *holdGates) giveUp(pane core.ID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if g := h.panes[pane]; g != nil {
		g.gaveUp = true
	}
}

func (a *App) handleUsageHold(now time.Time, e core.Event) {
	ev, ok := e.(core.UsageHoldChanged)
	if !ok {
		return
	}
	a.holds.set(ev.PaneID, ev.Wait, ev.Sentence)
	a.holds.setEnd(ev.PaneID, ev.WaitsUntil, ev.EndSentence)
	a.logHold(now, ev)
	if ag, ok := a.State.Agent(ev.AgentID); !ok || !ag.Hold.Holds() {
		a.withdrawToastOf(string(ev.AgentID))
	}
	a.announce(now, ev.AgentID)
}

func (a *App) holdRang(ag core.Agent) {
	if ag.Hold == nil {
		return
	}
	if a.heldRang == nil {
		a.heldRang = map[core.ID]time.Time{}
	}
	a.heldRang[ag.ID] = ag.Hold.WaitsSince
}

func (a *App) rangHold(ag core.Agent) bool {
	at, ok := a.heldRang[ag.ID]
	return ok && ag.Hold != nil && at.Equal(ag.Hold.WaitsSince)
}

func (a *App) logHold(now time.Time, ev core.UsageHoldChanged) {
	if a.Notify == nil || a.Notify.Log == nil {
		return
	}
	e := notify.Entry{At: now, Event: "hold", Key: string(ev.AgentID), Kind: "gone"}
	if ag, ok := a.State.Agent(ev.AgentID); ok && ag.Hold != nil {
		e.Kind = string(ag.Hold.Phase)
		if ask, ok := a.State.HoldAsk(ag.ID, now); ok {
			e.Title = ask.Bar.Title
		}
	}
	if !ev.WaitsUntil.IsZero() {
		e.Result = "waits until " + ev.WaitsUntil.Format(time.RFC3339)
	}
	a.Notify.Log.Record(e)
}

func (a *App) rebuildHoldGates() {
	for i := range a.State.Agents {
		pane := a.State.Agents[i].PaneID
		sentence, held := a.State.HoldsRequests(pane)
		a.holds.set(pane, held, sentence)
		until, ended := a.State.HoldWait(pane)
		a.holds.setEnd(pane, until, ended)
		if ag := a.State.Agents[i]; ag.Hold.Asks() {
			a.holdRang(ag)
		}
	}
}

func (a *App) tickUsageClock(now time.Time) {
	wake, ok := a.State.NextUsageWake(now)
	if !ok || now.Before(wake) || now.Sub(a.holds.ticked) < holdTickEvery {
		return
	}
	a.holds.ticked = now
	a.apply(now, core.TickUsage{At: now})
}

func (a *App) usageClockWake() (time.Time, bool) {
	wake, ok := a.State.NextUsageWake(a.clock())
	if !ok {
		return time.Time{}, false
	}
	return later(wake, a.holds.ticked.Add(holdTickEvery)), true
}

func later(x, y time.Time) time.Time {
	if x.After(y) {
		return x
	}
	return y
}

func (a *App) holdPing() time.Duration {
	if a.Accounts.HoldPing > 0 {
		return a.Accounts.HoldPing
	}
	return holdPingEvery
}

type heldRequest struct {
	pane      core.ID
	w         http.ResponseWriter
	body      []byte
	ping      []byte
	refuse    func(w http.ResponseWriter, sentence string)
	codex     bool
	committed bool
}

func (a *App) wait(ctx context.Context, r *heldRequest) bool {
	sentence, open, gaveUp, held := a.holds.of(r.pane)
	if !held {
		return true
	}
	start := a.clock()
	over := func() (string, bool) {
		until, ended, ok := a.holds.end(r.pane, start)
		return ended, ok && !a.clock().Before(until)
	}
	ended, isOver := over()
	if isOver {
		sentence = ended
	}
	if isOver || !streams(r.body) || r.codex && gaveUp {
		a.holdSays(core.HoldRequestRefused{PaneID: r.pane, At: a.clock()})
		r.refuse(r.w, sentence)
		return false
	}
	h := r.w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	r.w.WriteHeader(http.StatusOK)
	r.committed = true
	flush := http.NewResponseController(r.w)
	_ = flush.Flush()
	a.holdSays(core.HoldRequestWaits{PaneID: r.pane, At: a.clock()})
	tick := time.NewTicker(a.holdPing())
	defer tick.Stop()
	broke := func() bool {
		if r.codex {
			a.holds.giveUp(r.pane)
		}
		a.holdSays(core.HoldWaitBroke{PaneID: r.pane, At: a.clock()})
		return false
	}
	for {
		select {
		case <-open:
			return true
		case <-ctx.Done():
			return broke()
		case <-tick.C:
			if _, err := r.w.Write(r.ping); err != nil {
				return broke()
			}
			if err := flush.Flush(); err != nil {
				return broke()
			}
			if ended, ok := over(); ok {
				kind := "rate_limit_error"
				if r.codex {
					kind = "permission_error"
				}
				streamError(r.w, nil, kind, ended)
				return broke()
			}
			at := a.clock()
			a.postIfRoom(func() { a.apply(at, core.HoldRequestWaits{PaneID: r.pane, At: at}) })
		}
	}
}

const holdSaysWithin = 2 * time.Minute

func (a *App) holdSays(cmd core.Command) {
	at := a.clock()
	f := func() { a.apply(at, cmd) }
	select {
	case a.changes.results <- f:
		if a.OnOutput != nil {
			a.OnOutput()
		}
	case <-time.After(holdSaysWithin):
		slog.Warn("a held request's word found no room on the loop", "command", fmt.Sprintf("%T", cmd))
	}
}

func streamError(w http.ResponseWriter, body []byte, kind, msg string) {
	modelroute.StreamError(w, body, kind, msg)
}

func streams(body []byte) bool {
	var req struct {
		Stream bool `json:"stream"`
	}
	return json.Unmarshal(body, &req) == nil && req.Stream
}
