package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/notify"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/detect"
)

const engineCheckTimeout = 3 * time.Second

const engineStreamRecent = 30 * time.Second

type enginesState struct {
	fails       map[string]int
	lastErr     map[string]string
	pinging     map[string]bool
	next        time.Time
	closed      map[string]time.Time
	held        map[core.ID]heldEnd
	left        map[string][]sandboxContainer
	swept       map[string]bool
	vms         map[string]core.ID
	silentSince map[string]time.Time
	restarting  map[string]engineWay
	quitWait    time.Duration
}

type heldEnd struct {
	key               string
	s                 *session
	code              int
	controlled        bool
	startBy           analytics.Actor
	restart, starting bool
	container         sandboxContainer
	inContainer       bool
	at                time.Time
}

func (e *enginesState) init() {
	if e.fails == nil {
		e.fails, e.lastErr, e.pinging = map[string]int{}, map[string]string{}, map[string]bool{}
		e.closed, e.held, e.left = map[string]time.Time{}, map[core.ID]heldEnd{}, map[string][]sandboxContainer{}
		e.silentSince, e.restarting = map[string]time.Time{}, map[string]engineWay{}
	}
}

func (a *App) engineOfEnd(id core.ID, c sandboxContainer, inContainer bool, code int) string {
	if code == 0 || code == -1 {
		return ""
	}
	_, wt, p, ok := a.State.Pane(id)
	if !ok || p.Kind != core.PaneAgent && p.Kind != core.PaneShell {
		return ""
	}
	if inContainer && c.engine != nil && p.Sandbox.Type == core.SandboxDocker {
		return c.engine.Endpoint()
	}
	if inContainer && c.engine != nil && p.Sandbox.Type == core.SandboxVM {
		key := c.engine.Endpoint()
		if sp, ok := a.engines.vms[key]; ok && a.sbx.vm.busy[sp] == "" {
			return key
		}
	}
	if wt.RemEnv != "" && p.Sandbox.Type == core.SandboxDocker {
		return core.RemEnvEngineKey(wt.RemEnv)
	}
	return ""
}

func (a *App) holdEnd(now time.Time, id core.ID, h heldEnd) {
	a.engines.init()
	if f, ok := a.State.Engine(h.key); ok && f.Down() {
		if h.inContainer {
			a.engines.left[h.key] = append(a.engines.left[h.key], h.container)
		}
		a.apply(now, core.EngineStopped{Key: f.Key, Name: f.Name, App: f.App, RemEnv: f.RemEnv, At: f.StoppedAt, PaneIDs: a.endTriesIn(now, f.Name, []core.ID{id})})
		return
	}
	h.at = now
	a.engines.held[id] = h
	a.checkEngine(h.key)
}

func (a *App) checkEngine(key string) {
	a.engines.init()
	if a.engines.pinging[key] {
		return
	}
	a.engines.pinging[key] = true
	ping := a.enginePing(key)
	containers := a.containersOf(key)
	a.background(func() {
		posted := false
		defer func() {
			if !posted {
				a.post(func() { a.engines.pinging[key] = false })
			}
		}()
		ctx, cancel := context.WithTimeout(context.Background(), engineCheckTimeout)
		err := ping(ctx)
		cancel()
		there := containersThere
		if err == nil && len(containers) > 0 {
			ictx, icancel := context.WithTimeout(context.Background(), engineCheckTimeout)
			there = containersOn(ictx, containers)
			icancel()
		}
		posted = true
		a.post(func() { a.enginePinged(key, err, there) })
	})
}

func (a *App) containersOf(key string) []sandboxContainer {
	var out []sandboxContainer
	for _, c := range a.sbx.containers {
		if c.engine != nil && c.engine.Endpoint() == key {
			out = append(out, c)
		}
	}
	for _, h := range a.engines.held {
		if h.key == key && h.inContainer {
			out = append(out, h.container)
		}
	}
	return out
}

type containersAnswer int

const (
	containersThere containersAnswer = iota
	containersGone
	containersUnknown
)

func containersOn(ctx context.Context, cs []sandboxContainer) containersAnswer {
	out := containersGone
	for _, c := range cs {
		if c.id == "" {
			return containersThere
		}
		_, err := c.engine.Inspect(ctx, c.id)
		switch {
		case err == nil:
			return containersThere
		case !errors.Is(err, sandbox.ErrNoContainer):
			out = containersUnknown
		}
	}
	return out
}

func (a *App) enginePinged(key string, err error, there containersAnswer) {
	e := &a.engines
	e.pinging[key] = false
	now := a.now()
	f, known := a.State.Engine(key)
	if errors.Is(err, errRemEnvUnreachable) {
		return
	}
	if err == nil {
		e.fails[key] = 0
		a.engineAnswered(now, key)
		recent := now.Sub(e.closed[key]) < engineStreamRecent
		switch {
		case known && f.Down():
			a.apply(now, core.EngineRunsAgain{Key: key, At: now})
		case there == containersGone && (recent || a.heldFor(key)):
			a.engineStopNow(now, key, true)
			a.apply(now, core.EngineRunsAgain{Key: key, At: now})
		case there == containersUnknown && (recent || a.heldFor(key)):
		default:
			a.releaseHeld(now, key)
		}
		return
	}
	e.lastErr[key] = err.Error()
	if errors.Is(err, context.DeadlineExceeded) {
		if _, ok := e.silentSince[key]; !ok {
			e.silentSince[key] = now
		}
		return
	}
	delete(e.silentSince, key)
	e.fails[key]++
	if known && f.Down() {
		return
	}
	if e.fails[key] >= 2 || a.heldFor(key) || now.Sub(e.closed[key]) < engineStreamRecent {
		a.engineStopNow(now, key, false)
		return
	}
	e.next = now.Add(time.Second)
}

func (a *App) heldFor(key string) bool {
	for _, h := range a.engines.held {
		if h.key == key {
			return true
		}
	}
	return false
}

func (a *App) releaseHeld(now time.Time, key string) {
	for id, h := range a.engines.held {
		if h.key != key {
			continue
		}
		delete(a.engines.held, id)
		if h.inContainer {
			a.removeContainer(h.container)
		}
		if a.trying(id) {
			a.tryProgramEnded(now, id, h.s, h.code)
			continue
		}
		a.programEnded(now, id, h.s, h.code, h.controlled, h.startBy, h.restart, h.starting)
	}
}

func (a *App) engineStopNow(now time.Time, key string, restarted bool) {
	a.engineStopFor(now, key, restarted, false)
}

func (a *App) engineStopFor(now time.Time, key string, restarted, byRestart bool) {
	delete(a.engines.silentSince, key)
	var panes []core.ID
	for id, c := range a.sbx.containers {
		if c.engine != nil && c.engine.Endpoint() == key {
			panes = append(panes, id)
		}
	}
	for id, h := range a.engines.held {
		if h.key == key {
			panes = append(panes, id)
			delete(a.engines.held, id)
			if h.inContainer {
				a.engines.left[key] = append(a.engines.left[key], h.container)
			}
		}
	}
	if id, ok := strings.CutPrefix(key, "remenv:"); ok {
		panes = append(panes, a.remEnvDockerPanes(core.ID(id))...)
	}
	slices.Sort(panes)
	panes = slices.Compact(panes)
	name, app, remEnv := a.engineWords(key)
	panes = a.endTriesIn(now, name, panes)
	a.apply(now, core.EngineStopped{Key: key, Name: name, App: app, RemEnv: remEnv, At: now, Restarted: restarted, ByRestart: byRestart, PaneIDs: panes})
}

func (a *App) remEnvDockerPanes(remEnv core.ID) []core.ID {
	var out []core.ID
	for _, sp := range a.State.Spaces {
		for _, wt := range sp.Worktrees {
			if wt.RemEnv != remEnv {
				continue
			}
			for _, t := range wt.Tabs {
				for _, p := range t.Panes {
					if s, ok := a.sessions.lookup(p.ID); ok && !s.exited && p.Sandbox.Type == core.SandboxDocker {
						out = append(out, p.ID)
					}
				}
			}
		}
	}
	return out
}

func (a *App) engineWords(key string) (name, app string, remEnv core.ID) {
	if id, ok := strings.CutPrefix(key, "remenv:"); ok {
		remEnv = core.ID(id)
		name = "Docker"
		if h, ok := a.State.RemEnv(remEnv); ok {
			name = h.Name
		}
		return core.RemEnvEngineName(name), "", remEnv
	}
	f, _ := a.State.Engine(key)
	name = cmp.Or(a.perf.monitor.names[key], f.Name)
	if name == "" {
		for _, e := range a.sbx.detection.Engines {
			if e.Endpoint == key {
				name = e.Name
			}
		}
	}
	if name == "" && a.Sandbox.Engine != nil && a.Sandbox.Engine.Endpoint() == key {
		name = a.Sandbox.EngineInfo.Name
	}
	name = cmp.Or(name, "Docker")
	return name, detect.App(name), ""
}

var errRemEnvUnreachable = errors.New("the remote environment doesn't answer")

func (a *App) enginePing(key string) func(ctx context.Context) error {
	if id, ok := strings.CutPrefix(key, "remenv:"); ok {
		h, found := a.State.RemEnv(core.ID(id))
		which := h.Docker
		if which == "" {
			which = remenv.AnswerAccount
		}
		reach, _ := a.State.Reached(h.ID)
		linkUp := !reach.Down()
		return func(ctx context.Context) error {
			if !found {
				return errRemEnvUnreachable
			}
			api, done, err := a.remEnvAPI(h)
			if err != nil {
				return errRemEnvUnreachable
			}
			defer done()
			d, err := api.DiskUse(ctx, which)
			if linkUp && errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return fmt.Errorf("%s doesn't answer: %w", core.RemEnvEngineName(h.Name), context.DeadlineExceeded)
			}
			if err != nil {
				return errRemEnvUnreachable
			}
			if d.Images == 0 && d.BuildCache == 0 {
				return errors.New(core.RemEnvEngineName(h.Name) + " doesn't answer")
			}
			return nil
		}
	}
	if eng := a.engineClient(key); eng != nil {
		mon, ok := sandbox.MonitorOf(eng)
		if !ok {
			return func(context.Context) error { return nil }
		}
		return func(ctx context.Context) error {
			_, err := mon.Ping(ctx)
			return err
		}
	}
	name, _, _ := a.engineWords(key)
	return func(ctx context.Context) error {
		e := detect.Probe(ctx, name, key, engineCheckTimeout)
		if e.Running {
			return nil
		}
		return errors.New(cmp.Or(e.Err, name+" isn't running"))
	}
}

func (a *App) engineClient(key string) sandbox.Engine {
	if a.Sandbox.Engine != nil && a.Sandbox.Engine.Endpoint() == key {
		return a.Sandbox.Engine
	}
	a.sbx.mu.Lock()
	defer a.sbx.mu.Unlock()
	return a.sbx.clients[key]
}

func (a *App) engineStreamClosed(key string) {
	a.engines.init()
	a.engines.closed[key] = a.now()
	a.checkEngine(key)
}

func (a *App) tickEngines(now time.Time) {
	a.engines.init()
	m := &a.perf.monitor
	if m.engines == nil {
		m.containers, m.engines = map[core.ID]*containerWatch{}, map[string]*engineWatch{}
	}
	keys := map[string]bool{}
	for _, c := range a.sbx.containers {
		if c.engine == nil {
			continue
		}
		keys[c.engine.Endpoint()] = true
		if mon, ok := sandbox.MonitorOf(c.engine); ok {
			a.watchEngine(c.engine, mon)
		}
	}
	for _, h := range a.engines.held {
		keys[h.key] = true
	}
	a.noteSilentEngines(now)
	for _, f := range a.State.Engines {
		if f.Down() {
			keys[f.Key] = true
		}
		if f.Phase == core.EnginePhaseStarting && now.Sub(f.StartingAt) >= core.EngineStartWait {
			a.apply(now, core.EngineDidntStart{Key: f.Key, Error: cmp.Or(a.engines.lastErr[f.Key], f.Name+" isn't running")})
		}
	}
	if now.Before(a.engines.next) {
		return
	}
	for key := range a.silentKeys(now) {
		keys[key] = true
	}
	if len(keys) == 0 {
		return
	}
	a.engines.next = now.Add(PerfPingEvery)
	for key := range keys {
		a.checkEngine(key)
	}
}

func (a *App) enginesWake() (time.Time, bool) {
	var t time.Time
	ok := false
	if (len(a.sbx.containers) > 0 || len(a.engines.held) > 0 || len(a.engines.silentSince) > 0) && !a.engines.next.IsZero() {
		t, ok = a.engines.next, true
	}
	for _, f := range a.State.Engines {
		if f.Down() && !a.engines.next.IsZero() && (!ok || a.engines.next.Before(t)) {
			t, ok = a.engines.next, true
		}
		if f.Phase == core.EnginePhaseStarting {
			if due := f.StartingAt.Add(core.EngineStartWait); !ok || due.Before(t) {
				t, ok = due, true
			}
		}
	}
	return t, ok
}

func (a *App) engineSeen(now time.Time, eng sandbox.Engine) {
	if eng == nil {
		return
	}
	key := eng.Endpoint()
	name, app, _ := a.engineWords(key)
	if f, ok := a.State.Engine(key); ok && f.Name == name && f.App == app {
		return
	}
	a.apply(now, core.EngineSeen{Key: key, Name: name, App: app})
}

func (a *App) handleEngines(now time.Time, e core.Event) {
	switch ev := e.(type) {
	case core.EngineStartAsked:
		a.engines.init()
		a.engines.fails[ev.Key] = 0
		if way, ok := a.engines.restarting[ev.Key]; ok {
			delete(a.engines.restarting, ev.Key)
			if way.start != nil {
				a.startEngineBy(ev.Key, way.start)
				return
			}
		}
		a.startEngineApp(ev.Key, ev.App, ev.ByBento)
	case core.VMRestartAsked:
		a.restartVMFor(ev.SpaceID, ev.PaneID)
	case core.VMAsIsAsked:
		a.startVMAsIs(ev.PaneID)
	case core.EngineRestartAsked:
		a.restartEngine(ev.Key)
	case core.EngineOpenAsked:
		a.openEngineWindow(ev.App)
	case core.EngineCheckAsked:
		if sp, ok := a.engines.vms[ev.Key]; ok {
			a.startVMThenCheck(sp, ev.Key)
			return
		}
		a.checkEngine(ev.Key)
	case core.EngineBackAsked:
		for _, c := range a.engines.left[ev.Key] {
			a.removeContainer(c)
		}
		delete(a.engines.left, ev.Key)
		a.engineBack(now, ev.PaneIDs)
	case core.EngineRang:
		a.ring(now, ringing{
			ping:  core.Ping{ID: core.ID("engine:" + ev.Key), Kind: core.PingInput, Title: ev.Title, What: strings.ReplaceAll(ev.Body, "\n", " · ")},
			sound: notify.Input, custom: a.State.Settings.SoundInput,
			toast:   notify.Toast{ID: "engine:" + ev.Key, Title: ev.Title, Body: strings.ReplaceAll(ev.Body, "\n", " · ")},
			balloon: true,
		})
	case core.EngineLogged:
		a.Notify.Log.Record(notify.Entry{At: now, Event: ev.Event, Key: ev.Key, Title: ev.Name, Where: ev.Detail})
	case core.EngineInterruptAsked:
		for _, id := range ev.AgentIDs {
			if ag, ok := a.State.Agent(id); ok {
				a.interruptAgent(now, ag)
			}
		}
	}
}

func (a *App) engineIsVM(key string, spaceID core.ID) {
	a.engines.init()
	if a.engines.vms == nil {
		a.engines.vms = map[string]core.ID{}
	}
	a.engines.vms[key] = spaceID
}

func (a *App) startVMThenCheck(spaceID core.ID, key string) {
	sp, ok := a.State.Space(spaceID)
	if !ok || !a.limaThere(a.sbx.detection) {
		a.checkEngine(key)
		return
	}
	l := a.lima(a.sbx.detection)
	spec := a.vmSpec(sp, nil)
	a.background(func() {
		spec.Mounts = l.Remembered(spec.Name)
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
		defer cancel()
		_, err := a.ensureVM(ctx, l, spec, nil)
		a.post(func() {
			if err != nil {
				a.engines.lastErr[key] = err.Error()
			}
			a.checkEngine(key)
		})
	})
}

func engineAppCommand(goos, app string, background bool) []string {
	switch {
	case app == "":
		return nil
	case goos == "darwin" && background:
		return []string{"open", "-g", "-a", app}
	case goos == "darwin":
		return []string{"open", "-a", app}
	case goos == "linux" && app == "Docker" && background:
		return []string{"systemctl", "--user", "start", "docker-desktop"}
	}
	return nil
}

func (a *App) startEngineApp(key, app string, byBento bool) {
	if app == "" {
		return
	}
	cmd := engineAppCommand(a.State.LocalOS, app, true)
	if cmd == nil {
		name, _, _ := a.engineWords(key)
		a.apply(a.now(), core.EngineDidntStart{Key: key, Error: cmp.Or(a.engines.lastErr[key], name+" isn't running")})
		return
	}
	if !byBento {
		a.Analytics.CountBy(analytics.You, func(u *reportpb.Usage) { u.Sandboxes.ContainerEngineAppOpened++ })
	}
	a.background(func() {
		_ = a.programs().Command(context.Background(), cmd[0], cmd[1:]...).Run()
		a.post(a.RefreshSandboxDetection)
	})
}

func (a *App) openEngineWindow(app string) {
	cmd := engineAppCommand(a.State.LocalOS, app, false)
	if cmd == nil {
		return
	}
	a.background(func() {
		_ = a.programs().Command(context.Background(), cmd[0], cmd[1:]...).Run()
	})
}

func (a *App) engineBack(now time.Time, panes []core.ID) {
	after := a.State.Settings.SleepAfterFor()
	shown := a.State.ShownTab()
	var could []core.Agent
	for _, id := range panes {
		ag, ok := a.State.AgentForPane(id)
		if !ok || ag.Status == core.Interrupted {
			continue
		}
		if tab, ok := a.State.TabOfPane(id); ok && tab.ID == shown {
			continue
		}
		could = append(could, ag)
	}
	asleep := map[core.ID]bool{}
	if after > 0 {
		for _, ag := range a.overKeepAwake(now, could, after, core.Agent.IdleSince) {
			asleep[ag.PaneID] = true
		}
	}
	for _, id := range panes {
		if asleep[id] {
			a.apply(now, core.SleepAgents{PaneIDs: []core.ID{id}, Auto: true})
			continue
		}
		if a.boot.deferred && a.boot.drawn {
			if !slices.Contains(a.boot.queue, id) {
				a.boot.queue = append(a.boot.queue, id)
				a.boot.done = time.Time{}
			}
			continue
		}
		a.startAgent(now, id, true)
	}
	a.noteQueue(now)
}

const (
	engineStartAction   = "start_engine"
	engineLeaveAction   = "dont_start"
	engineRestartAction = "restart_engine"
)

func engineAction(action string) bool {
	return action == engineStartAction || action == engineLeaveAction || action == engineRestartAction
}

func (a *App) engineActionRow(sc toolScope, row core.ApprovalItem, p map[string]string) (core.ApprovalItem, error) {
	if silent := a.silentEngines(); len(silent) > 0 && p["action"] != engineLeaveAction || p["action"] == engineRestartAction {
		if r, err, ok := a.silentEngineRow(sc, row, p, silent); ok {
			return r, err
		}
	}
	var down []core.EngineFact
	for _, f := range a.State.Engines {
		if f.Down() {
			down = append(down, f)
		}
	}
	if len(down) == 0 {
		return row, errors.New("no Docker engine bento's agents ran in has stopped: there is nothing to start or leave alone")
	}
	f := down[0]
	if name := strings.TrimSpace(p["engine"]); name != "" {
		i := slices.IndexFunc(down, func(f core.EngineFact) bool { return strings.EqualFold(f.Name, name) || f.Key == name })
		if i < 0 {
			var names []string
			for _, f := range down {
				names = append(names, f.Name)
			}
			return row, errors.New("no stopped engine is called " + name + ": " + strings.Join(names, ", "))
		}
		f = down[i]
	} else if len(down) > 1 {
		return row, errors.New("several engines stopped: name one in engine")
	}
	p["agent"], p["engine_key"] = "", f.Key
	if ag, ok := a.State.AgentForPane(sc.pane); ok {
		p["agent"] = string(ag.ID)
	}
	agents, shells := a.State.EngineWaiting(f.Key)
	waits := core.EngineWaitWords(len(agents), len(shells))
	switch {
	case p["action"] == engineLeaveAction:
		row.Title, row.Verb, row.Detail = "Leave "+f.Name+" stopped", "Don't Start", "bento starts nothing by itself for this stop; "+waits
	case f.CanStart():
		row.Title, row.Verb, row.Detail = "Start "+f.Name, "Start "+f.Name, "bento opens "+f.App+" on this Mac; "+waits+" and come back when it runs"
	default:
		row.Title, row.Verb, row.Detail = "Ask "+f.Name+" again", "Try Again", "bento can't start it; "+waits+" and come back when it runs"
	}
	return row, nil
}

func engineActionCommand(p map[string]string) core.Command {
	switch {
	case p["action"] == engineLeaveAction:
		return core.DontStartEngine{Key: p["engine_key"]}
	case p["action"] == engineRestartAction:
		return core.RestartEngine{Key: p["engine_key"]}
	case p["silent"] == "true":
		return core.CheckEngine{Key: p["engine_key"]}
	}
	return core.StartEngine{Key: p["engine_key"]}
}
