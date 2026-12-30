package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/helper"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

var errLeftHelper = errors.New("what ran in this tab in the background ended, and the Beta that kept it there is off: Restart starts the shell inside Bento")

type helperRun struct {
	dialMu           sync.Mutex
	mu               sync.Mutex
	api              remenv.API
	closes           int
	refused          string
	mayStart         atomic.Bool
	fg               map[core.ID]helperFront
	terms            map[core.ID]string
	relayMu          sync.Mutex
	quitting         func(first bool) error
	lid              func(held bool) error
	guardsLid        bool
	awakeHandOver    func(restarting, lid bool) error
	bridgesAwake     bool
	relay            string
	detach           func()
	attaching        chan struct{}
	attachingOn      sync.Once
	attachGen        int
	tell             func([]helper.KeptState) error
	told             []helper.KeptState
	keys             func(helper.KeptKeys) error
	keysSig          string
	carriedReading   bool
	keysGen          int
	relayNext        time.Time
	relayOwed        bool
	allow            func([]remenv.Allowance) error
	services         func([]helper.KeptService) error
	allowSent        []remenv.Allowance
	counts           bool
	renewsAlways     bool
	renews           map[core.ID]bool
	servers          map[core.ID]string
	sendMu           sync.Mutex
	byHand           map[string]bool
	updated          map[core.ID]bool
	gone             map[core.ID]bool
	updateAsked      bool
	whenIdle         bool
	keptAtStart      [2]int
	busyAtStart      bool
	handOverWhenIdle bool
	cant             *helper.CantHandOver
	came             *core.Reminder
	otherWire        bool
	renewal          renewal
	plans            []mcpStart
	inBento          map[core.ID]bool
	inBentoMu        sync.Mutex
	pid              int
	endedThere       map[core.ID]bool
	silent           atomic.Bool
	hang             helperHang
}

func (h *helperRun) attachSlot() chan struct{} {
	h.attachingOn.Do(func() { h.attaching = make(chan struct{}, 1) })
	return h.attaching
}

func (h *helperRun) keepPlans(plans []mcpStart) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.plans = plans
}

func (h *helperRun) takePlans() []mcpStart {
	h.mu.Lock()
	defer h.mu.Unlock()
	plans := h.plans
	h.plans = nil
	return plans
}

func (h *helperRun) markGone(paneID core.ID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.gone == nil {
		h.gone = map[core.ID]bool{}
	}
	h.gone[paneID] = true
}

func (h *helperRun) markEndedThere(paneID core.ID) {
	h.mu.Lock()
	if h.endedThere == nil {
		h.endedThere = map[core.ID]bool{}
	}
	h.endedThere[paneID] = true
	h.mu.Unlock()
	h.markGone(paneID)
}

func (h *helperRun) takeEndedThere(paneID core.ID) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	was := h.endedThere[paneID]
	delete(h.endedThere, paneID)
	return was
}

func (h *helperRun) endsByUpdate(paneID core.ID) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.updated[paneID]
}

func (h *helperRun) takeUpdated(paneID core.ID) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	was := h.updated[paneID]
	delete(h.updated, paneID)
	return was
}

func (h *helperRun) takeGone(paneID core.ID) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	was := h.gone[paneID]
	delete(h.gone, paneID)
	return was
}

func (h *helperRun) relayAddr() string {
	h.relayMu.Lock()
	defer h.relayMu.Unlock()
	return h.relay
}

func (h *helperRun) forget(paneID core.ID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.terms, paneID)
	delete(h.fg, paneID)
}

func (h *helperRun) keep(paneID core.ID, id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.terms == nil {
		h.terms = map[core.ID]string{}
	}
	h.terms[paneID] = id
}

type helperFront struct {
	pgrp, program           int
	password, passwordKnown bool
	cwd                     string
}

func (a *App) keepsRunning() bool {
	return a.Helper != nil
}

func (a *App) noteHelperBeta() { a.helperRun.mayStart.Store(a.keepsRunning()) }

func (a *App) helperTermLost(paneID core.ID) {
	a.helperRun.markGone(paneID)
	a.post(func() {
		p, ok := a.anyPane(paneID)
		if !ok || p.HelperTerm == "" || p.Kind == core.PaneAgent {
			return
		}
		a.helperRun.takeGone(paneID)
		a.helperRun.forget(paneID)
		a.apply(a.now(), core.SetPaneHelperTerm{PaneID: paneID})
		if p.InSandbox {
			a.dropKeptContainer(paneID)
		}
	})
}

func (a *App) helperAPI(ctx context.Context) (remenv.API, func(), error) {
	h := &a.helperRun
	if api := h.liveAPI(); api != nil {
		return api, func() {}, nil
	}
	h.dialMu.Lock()
	defer h.dialMu.Unlock()
	h.mu.Lock()
	if h.api != nil && !h.api.Ended() {
		api := h.api
		h.mu.Unlock()
		return api, func() {}, nil
	}
	if h.api != nil {
		_ = h.api.Close()
		h.api = nil
		h.dropRelay()
	}
	closes := h.closes
	h.mu.Unlock()
	a.updateHelper(ctx)
	connect := a.Helper.Connect
	if !h.mayStart.Load() {
		connect = a.Helper.Dial
	}
	api, err := connect(ctx)
	h.mu.Lock()
	defer h.mu.Unlock()
	if err == nil && h.closes != closes {
		_ = api.Close()
		return nil, nil, errors.New("Bento's link to its daemon closed while it connected")
	}
	if errors.Is(err, helper.ErrNotOwn) && err.Error() != h.refused {
		h.refused = err.Error()
		log.Printf("%v", err)
	}
	if err != nil {
		return nil, nil, err
	}
	h.refused = ""
	h.api = api
	if a.hooks != nil {
		a.background(func() { a.attachAgain(api) })
	}
	return api, func() {}, nil
}

func (a *App) attachAgain(api remenv.API) {
	ctx, cancel := context.WithTimeout(a.closing, time.Minute)
	defer cancel()
	if _, err := a.attachRelay(ctx, api); err != nil {
		log.Printf("bento's link to its helper was made again; attaching its relay again failed: %v", err)
	}
}

func (h *helperRun) liveAPI() remenv.API {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.api != nil && !h.api.Ended() {
		return h.api
	}
	return nil
}

func (a *App) closeHelper() {
	h := &a.helperRun
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closes++
	if h.api != nil {
		_ = h.api.Close()
		h.api = nil
	}
	h.dropRelay()
}

func (h *helperRun) dropRelay() {
	h.relayMu.Lock()
	defer h.relayMu.Unlock()
	h.dropRelayLocked()
}

func (h *helperRun) dropRelayLocked() {
	if h.detach != nil {
		h.detach()
	}
	h.relay, h.detach, h.tell, h.told = "", nil, nil, nil
	h.quitting = nil
	h.lid, h.guardsLid = nil, false
	h.awakeHandOver, h.bridgesAwake = nil, false
	h.keys, h.keysSig = nil, ""
	h.allow, h.allowSent, h.counts = nil, nil, false
	h.services = nil
}

func (a *App) helperRelay(ctx context.Context) (string, error) {
	api, _, err := a.helperAPI(ctx)
	if err != nil {
		a.helperRun.renewal.openRenewals()
		return "", err
	}
	return a.attachRelay(ctx, api)
}

func (a *App) attachRelay(ctx context.Context, api remenv.API) (string, error) {
	h := &a.helperRun
	select {
	case h.attachSlot() <- struct{}{}:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	defer func() { <-h.attachSlot() }()
	if r := h.relayAddr(); r != "" {
		return r, nil
	}
	actx, cancel := context.WithTimeout(ctx, relayAttachWait)
	defer cancel()
	rel, err := a.Helper.AttachRelay(actx, a.hooks.Addr(), a.adoptKept)
	if err != nil {
		return "", err
	}
	h.mu.Lock()
	same := h.api == api
	h.mu.Unlock()
	if !same {
		rel.Detach()
		return "", errors.New("Bento's link to its daemon ended while it attached")
	}
	counts, renewsAlways, lid, bridges := false, false, false, false
	if hello, err := api.Hello(ctx); err == nil {
		counts = slices.Contains(hello.Capabilities, remenvapi.HelperUsage)
		renewsAlways = slices.Contains(hello.Capabilities, remenvapi.HelperRenewsAlways)
		lid, bridges = guardsLid(hello.Capabilities), bridgesAwake(hello.Capabilities)
	}
	h.relayMu.Lock()
	h.attachGen++
	gen := h.attachGen
	h.counts, h.renewsAlways = counts, renewsAlways
	h.relay, h.detach, h.tell, h.told = rel.Addr, rel.Detach, rel.Tell, nil
	h.quitting = rel.Quitting
	h.lid, h.guardsLid = rel.Lid, lid
	h.awakeHandOver, h.bridgesAwake = rel.AwakeHandOver, bridges
	h.keys, h.keysSig = rel.Keys, ""
	h.allow, h.allowSent = rel.Allow, nil
	h.services = rel.Services
	h.relayMu.Unlock()
	if len(rel.Ended) > 0 {
		h.mu.Lock()
		if h.byHand == nil {
			h.byHand = map[string]bool{}
		}
		for _, id := range rel.Ended {
			h.byHand[id] = true
		}
		h.mu.Unlock()
	}
	a.logHelperAttach(rel)
	a.sayDaemon(rel)
	if rel.Usage != nil {
		a.background(func() { a.takeLiveHelperUsage(rel) })
	}
	if rel.Refused != nil {
		a.background(func() { a.hearRefusedKeys(rel) })
	}
	a.post(a.keptTypedAliases)
	if rel.OpenAgent != "" && a.OpenAgent != nil {
		id := rel.OpenAgent
		a.post(func() { a.OpenAgent(id) })
	}
	if rel.Gone != nil {
		crash.Go("watching the attach to bento's helper", func() { a.watchAttach(rel.Gone, gen) })
	}
	return rel.Addr, nil
}

const relayAttachWait = 30 * time.Second

const reattachTries = 5

const reattachPause = 2 * time.Second

func (a *App) watchAttach(gone <-chan struct{}, gen int) {
	select {
	case <-gone:
	case <-a.closing.Done():
		return
	}
	h := &a.helperRun
	h.relayMu.Lock()
	mine := h.attachGen == gen && h.relay != ""
	if mine {
		h.dropRelayLocked()
	}
	h.relayMu.Unlock()
	if !mine {
		return
	}
	a.logHelper(helperEvent{Event: helperAttachEnded, Why: "the helper ended this bento's attach; attaching again"})
	for try := 1; try <= reattachTries; try++ {
		h.mu.Lock()
		api := h.api
		h.mu.Unlock()
		if api == nil || api.Ended() {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		_, err := a.attachRelay(ctx, api)
		cancel()
		if err == nil {
			log.Printf("bento's helper ended this bento's attach to its relay: attached again")
			return
		}
		log.Printf("bento's helper ended this bento's attach to its relay; attaching again failed (%d of %d): %v", try, reattachTries, err)
		select {
		case <-time.After(reattachPause):
		case <-a.closing.Done():
			return
		}
	}
}

func (h *helperRun) endedByHand(id string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	was := h.byHand[id]
	delete(h.byHand, id)
	return was
}

func (a *App) tickHelperRelay(now time.Time) {
	h := &a.helperRun
	if now.Before(h.relayNext) {
		h.relayOwed = true
		return
	}
	h.relayNext, h.relayOwed = a.looks.next(now), false
	a.tickHelperTell()
	a.tickHelperAllowances()
	a.tickHelperKeys()
}

func (a *App) helperRelayWake() (time.Time, bool) {
	h := &a.helperRun
	return h.relayNext, h.relayOwed
}

func (a *App) tickHelperTell() {
	h := &a.helperRun
	h.relayMu.Lock()
	tell, told := h.tell, h.told
	h.relayMu.Unlock()
	if tell == nil {
		a.forgetEndedDaemon()
		return
	}
	states := a.keptStates()
	if slices.Equal(states, told) {
		return
	}
	h.relayMu.Lock()
	h.told = states
	h.relayMu.Unlock()
	a.background(func() {
		h.sendMu.Lock()
		defer h.sendMu.Unlock()
		h.relayMu.Lock()
		latest, tell := h.told, h.tell
		h.relayMu.Unlock()
		if tell != nil {
			_ = tell(latest)
		}
	})
}

func (a *App) keptStates() []helper.KeptState {
	var out []helper.KeptState
	st := a.State.Settings
	notifies, quietUntil := !st.ToastOff && !st.MuteNoEnd, st.MutedUntil
	for _, ag := range a.State.KeptAgents() {
		_, _, p, ok := a.State.Pane(ag.PaneID)
		if !ok {
			continue
		}
		name := toastName(ag.Name)
		if title := a.tabTitle(ag.TabID); title != "" {
			name = title + " — " + name
		}
		sp, _ := a.State.Space(ag.SpaceID)
		place, row := sp.Name, cmp.Or(ag.Name, "agent")+" · "+sp.Name
		for _, wt := range sp.Worktrees {
			if wt.ID == ag.WorktreeID {
				place += " · " + wt.DisplayName()
				row += " / " + wt.DisplayName()
			}
		}
		status := helper.StatusIdle
		switch {
		case ag.Status == core.Blocked || ag.Waiting.Kind != core.WaitNone:
			status = helper.StatusWaiting
		case ag.Status == core.Working:
			status = helper.StatusWorking
		case ag.Status == core.Done:
			status = helper.StatusDone
		}
		out = append(out, helper.KeptState{Term: p.HelperTerm, AgentID: string(ag.ID), Name: name, Place: place, Status: status,
			Row: row, Notifies: notifies, QuietUntil: quietUntil})
	}
	return out
}

func (a *App) adoptKept(o helper.Opened) error {
	kept := o.Kept
	defer a.helperRun.renewal.openRenewals()
	if len(o.Usage) > 0 {
		if err := a.takeHelperUsage(o.Usage); err != nil {
			return fmt.Errorf("counting what Bento's daemon read: %w", err)
		}
	}
	if rn := o.Renewed; rn != (helper.RenewedWhileClosed{}) {
		a.Analytics.CountBy(analytics.Bento, func(u *reportpb.Usage) {
			u.KeepRunning.SignInsRenewedWhileClosed.Chatgpt += rn.ChatGPT
			u.KeepRunning.SignInsRenewedWhileClosed.NotKept += rn.NotKept
		})
	}
	for _, st := range a.helperRun.takePlans() {
		a.planMCP(st)
	}
	var cut []core.ID
	for term, b := range kept {
		var w agent.Kept
		if json.Unmarshal(b, &w) != nil || w.Pane == "" {
			continue
		}
		a.hooks.Adopt(w.Pane, agent.Tokens{Hook: w.Hook, Tools: w.Tools})
		a.post(func() { a.adoptStart(w) })
		if w.Server != "" {
			a.helperRun.setServer(w.Pane, w.Server)
			pane := w.Pane
			a.post(func() { a.attachKeptServerAgain(pane) })
		}
		if slices.Contains(o.Cut, term) {
			cut = append(cut, w.Pane)
		}
		if len(w.MCPAliases) > 0 {
			a.hooks.SetMCPAliases(w.Pane, w.MCPAliases)
		}
		if waited := o.Waited[term]; waited > 0 {
			pane := w.Pane
			a.post(func() { a.apply(a.now(), core.AgentWaitedForBento{PaneID: pane, Waited: waited}) })
		}
	}
	if len(cut) > 0 {
		a.post(func() { a.apply(a.now(), core.RepliesCut{PaneIDs: cut}) })
	}
	return nil
}

func (a *App) helperBase() string {
	if !a.keepsRunning() || a.hooks == nil {
		return ""
	}
	if r := a.helperRun.liveRelay(); r != "" {
		return "http://" + r
	}
	return ""
}

func (h *helperRun) liveRelay() string {
	r := h.relayAddr()
	if r == "" {
		return ""
	}
	h.mu.Lock()
	ended := h.api != nil && h.api.Ended()
	h.mu.Unlock()
	if ended {
		return ""
	}
	return r
}

func (a *App) helperRelayReady(now time.Time, paneID core.ID, resume bool) bool {
	if !a.keepsRunning() || a.hooks == nil || a.helperRun.liveRelay() != "" || a.startsInBento(paneID) {
		return true
	}
	sp, _, _, _ := a.State.Pane(paneID)
	a.background(func() {
		_, err := a.helperRelay(context.Background())
		read := a.readForStart(sp)
		if err != nil && a.helperDoesntAnswer(err.Error()) {
			a.post(func() { a.startWithRead(paneID, resume, read) })
			return
		}
		a.post(func() {
			if err != nil {
				a.apply(a.now(), core.SetPaneStart{PaneID: paneID, Error: a.helperUnreached(paneID, "agents", err), At: a.now()})
				a.agentStartFailed(paneID, err)
				return
			}
			a.startWithRead(paneID, resume, read)
		})
	})
	return false
}

func (a *App) helperUnreached(paneID core.ID, what string, err error) string {
	return a.helperSaid(paneID, "Bento couldn't reach its daemon, which keeps "+what+" running in the background.", err)
}

func (a *App) startHelperShell(paneID core.ID, p core.Pane, opts term.Options, kept []byte, rebase string) *term.Session {
	return a.startHelperTerm(paneID, p.HelperTerm, opts, kept, rebase)
}

func (a *App) startHelperTerm(paneID core.ID, had string, opts term.Options, appKept []byte, rebase string) *term.Session {
	s, err := a.startHelperTermOr(paneID, had, opts, appKept, rebase)
	if err != nil {
		a.lookDidntStart(paneID, err)
	}
	return s
}

func (a *App) startHelperTermOr(paneID core.ID, had string, opts term.Options, appKept []byte, rebase string) (*term.Session, error) {
	argv, env := term.ProgramLine(opts)
	spec := remenv.TermSpec{Dir: opts.Dir, Argv: argv, Env: env, EnvExact: true, AppKept: appKept}
	on := a.keepsRunning()
	pane, _ := a.anyPane(paneID)
	agentPane := pane.Kind == core.PaneAgent
	road := a.helperRoad(paneID, "the shell")
	if agentPane {
		road = a.helperRoad(paneID, "the agent")
	}
	if had == "" {
		road.preload = opts.Preload
	} else {
		a.helperRun.keep(paneID, had)
		road.waitSize = a.paneGrid(paneID, true).wait
	}
	create := func(ctx context.Context, api remenv.API, _ io.Writer, cols, rows int) (string, error) {
		if had != "" {
			probe, cancel := context.WithTimeout(ctx, keptAttachWait)
			exited, err := keptProbe(probe, api, had, cols, rows)
			cancel()
			if err == nil && !exited {
				return had, nil
			}
			if err != nil && !errors.Is(err, remenv.ErrNoTerminal) && a.helperDoesntAnswer(err.Error()) {
				return "", errHelperSilent
			}
		}
		if !on {
			a.post(func() { a.apply(a.now(), core.SetPaneHelperTerm{PaneID: paneID}) })
			return "", errLeftHelper
		}
		if rebase != "" {
			relay, err := a.helperRelay(ctx)
			if err != nil {
				return "", err
			}
			for i := range spec.Env {
				spec.Env[i] = strings.ReplaceAll(spec.Env[i], rebase, "http://"+relay)
			}
			rebase = ""
		}
		spec.Cols, spec.Rows = cols, rows
		return api.CreateTerminal(ctx, spec)
	}
	kept := func(id string) {
		a.helperRun.keep(paneID, id)
		a.post(func() {
			if p, ok := a.anyPane(paneID); ok && p.HelperTerm != id {
				a.apply(a.now(), core.SetPaneHelperTerm{PaneID: paneID, Term: id})
			}
		})
	}
	cols, rows := opts.Cols, opts.Rows
	if cols <= 0 || rows <= 0 {
		cols, rows = 80, 24
	}
	var link linkSaid
	if agentPane {
		link = a.helperAgentLink(paneID)
	}
	return a.keptTerminalOr(road, cols, rows, create, kept, link)
}

func helperAgentNotStarted(err error) error {
	return errors.New(helperNotStartedWords("Bento couldn't start the agent in its daemon.", err))
}

func helperNotStartedWords(sentence string, err error) string {
	why := said.Of(err)
	if why == "" || bentosPlace.MatchString(why) {
		return sentence
	}
	return sentence + " " + sentenceCase(said.Cut(why, helperWhyMax))
}

const helperWhyMax = 400

var bentosPlace = regexp.MustCompile(`\.sock\b|(^|\s)(/private)?/(tmp|var/folders)/`)

func (a *App) helperRoad(paneID core.ID, what string) termRoad {
	return termRoad{
		pane: paneID,
		unreachable: func(_ <-chan struct{}, err error) string {
			return a.helperSaid(paneID, "Bento couldn't reach its daemon.", err)
		},
		notStarted: func(err error) string {
			if errors.Is(err, remenv.ErrOtherWire) {
				a.post(a.helperOfOtherWire)
				return "Bento's daemon runs from an older Bento, which this one can't talk to: update the daemon from the balloon to reach " + what + "."
			}
			plain := "Bento's daemon didn't start " + what + "."
			if say := a.helperSaid(paneID, plain, err); say != plain || errors.Is(err, helper.ErrNotRunning) {
				return say
			}
			return helperNotStartedWords(plain, err)
		},
		fresh: func(ctx context.Context) (remenv.API, func(), error) {
			if a.helperRun.silent.Load() {
				return nil, nil, errHelperSilent
			}
			api, release, err := a.helperAPI(ctx)
			if errors.Is(err, helper.ErrNotRunning) {
				a.helperTermLost(paneID)
			}
			return api, release, err
		},
		known: func() (remenv.API, func(), error) {
			if a.helperRun.silent.Load() {
				return nil, nil, errHelperSilent
			}
			return a.helperAPI(context.Background())
		},
		attach: func(ctx context.Context, id string, from *uint64) (remenv.TermStream, error) {
			if fa, ok := a.Helper.(helper.FromAttacher); ok {
				return fa.AttachTerminalFrom(ctx, id, from, a.helperForeground(paneID))
			}
			return a.Helper.AttachTerminal(ctx, id, a.helperForeground(paneID))
		},
		foreground: func() (int, int, bool) { return a.helperFrontOf(paneID) },
		password:   func() (bool, bool) { return a.helperPasswordOf(paneID) },
		said: func(id, event string, err error, tries int) {
			a.logLink(helperLinkName, id, event, err, tries)
		},
		keys:  func(id, event string, waited time.Duration) { a.logKeys(helperLinkName, id, event, waited) },
		agent: a.agentPane(paneID),
	}
}

const helperLinkName = "This Mac's helper"

func (a *App) helperForeground(paneID core.ID) func(remenv.Front) {
	return func(f remenv.Front) {
		h := &a.helperRun
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.fg == nil {
			h.fg = map[core.ID]helperFront{}
		}
		h.fg[paneID] = helperFront{pgrp: f.PID, program: f.Program, password: f.Password, passwordKnown: f.PasswordKnown, cwd: f.Cwd}
	}
}

func (a *App) helperPasswordOf(paneID core.ID) (on, known bool) {
	h := &a.helperRun
	h.mu.Lock()
	defer h.mu.Unlock()
	f := h.fg[paneID]
	return f.password, f.passwordKnown
}

func (a *App) helperShellDir(paneID core.ID) func() (string, bool) {
	return func() (string, bool) {
		h := &a.helperRun
		h.mu.Lock()
		defer h.mu.Unlock()
		cwd := h.fg[paneID].cwd
		return cwd, cwd != ""
	}
}

func (a *App) helperFrontOf(paneID core.ID) (pgrp, program int, ok bool) {
	h := &a.helperRun
	h.mu.Lock()
	defer h.mu.Unlock()
	f := h.fg[paneID]
	return f.pgrp, f.program, f.pgrp > 0
}

func (a *App) closeHelperPaneTerm(paneID core.ID) (ended func()) {
	h := &a.helperRun
	h.mu.Lock()
	id := h.terms[paneID]
	delete(h.terms, paneID)
	delete(h.fg, paneID)
	h.mu.Unlock()
	if id == "" || a.Helper == nil {
		return func() {}
	}
	return a.backgroundDone(func() {
		api, release, err := a.helperAPI(context.Background())
		if err != nil {
			return
		}
		defer release()
		_ = api.CloseTerminal(context.Background(), id)
	})
}
