package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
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
	a.announce(now, ev.AgentID)
}

func (a *App) rebuildHoldGates() {
	for i := range a.State.Agents {
		pane := a.State.Agents[i].PaneID
		sentence, held := a.State.HoldsRequests(pane)
		a.holds.set(pane, held, sentence)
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
	if !streams(r.body) || r.codex && gaveUp {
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
	body = bytes.TrimSpace(body)
	if !json.Valid(body) || len(body) == 0 {
		body, _ = json.Marshal(map[string]any{"type": "error", "error": map[string]string{"type": kind, "message": msg}})
	}
	_, _ = w.Write([]byte("event: error\ndata: "))
	_, _ = w.Write(body)
	_, _ = w.Write([]byte("\n\n"))
	_ = http.NewResponseController(w).Flush()
}

func streams(body []byte) bool {
	var req struct {
		Stream bool `json:"stream"`
	}
	return json.Unmarshal(body, &req) == nil && req.Stream
}
