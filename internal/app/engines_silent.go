package app

import (
	"cmp"
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

type engineWay struct {
	quit, start    []string
	hand, quitHand string
}

const menuBarQuit = "Quit it from its menu bar, then press Try Again."

func engineRestartWay(goos, name, endpoint string) engineWay {
	switch {
	case name == "OrbStack" && goos == "darwin":
		return engineWay{quit: []string{"orb", "stop"}, quitHand: menuBarQuit}
	case name == "Docker Desktop" && goos == "darwin":
		return engineWay{quit: []string{"osascript", "-e", `quit app "Docker"`}, quitHand: menuBarQuit}
	case name == "Docker Desktop" && goos == "linux":
		return engineWay{quit: []string{"systemctl", "--user", "stop", "docker-desktop"},
			quitHand: "Stop it from a terminal: systemctl --user stop docker-desktop, then press Try Again."}
	case name == "Rancher Desktop" && goos == "darwin":
		return engineWay{quit: []string{"osascript", "-e", `quit app "Rancher Desktop"`}, quitHand: menuBarQuit}
	case name == "Colima":
		profile := colimaProfile(endpoint)
		args := []string{}
		if profile != "" && profile != "default" {
			args = []string{"--profile", profile}
		}
		return engineWay{quit: append([]string{"colima", "stop"}, args...), start: append([]string{"colima", "start"}, args...),
			quitHand: "Stop it from a terminal: " + strings.Join(append([]string{"colima", "stop", "--force"}, args...), " ") + ", then press Try Again."}
	case name == "Lima":
		if inst := limaInstance(endpoint); inst != "" {
			return engineWay{quit: []string{"limactl", "stop", inst}, start: []string{"limactl", "start", inst},
				quitHand: "Stop it from a terminal: limactl stop --force " + inst + ", then press Try Again."}
		}
	case goos == "linux" && name == "Docker":
		return engineWay{hand: "Restart Docker from a terminal: sudo systemctl restart docker"}
	}
	return engineWay{hand: "Restart " + name + ", then press Try Again."}
}

func colimaProfile(endpoint string) string {
	dir := filepath.Base(filepath.Dir(strings.TrimPrefix(endpoint, "unix://")))
	if dir == ".colima" {
		return ""
	}
	return dir
}

func limaInstance(endpoint string) string {
	p := strings.TrimPrefix(endpoint, "unix://")
	if filepath.Base(filepath.Dir(p)) != "sock" {
		return ""
	}
	return filepath.Base(filepath.Dir(filepath.Dir(p)))
}

func (a *App) engineWayOf(key string) engineWay {
	if id, ok := strings.CutPrefix(key, "remenv:"); ok {
		h, _ := a.State.RemEnv(core.ID(id))
		name := cmp.Or(h.Name, "the remote environment")
		cmd := "sudo systemctl restart docker"
		if h.Docker == remenv.AnswerAccount {
			cmd = "systemctl --user restart docker"
		}
		return engineWay{hand: "Restart Docker on " + name + " from a terminal there: " + cmd}
	}
	if sp, ok := a.engines.vms[key]; ok {
		hand := "Stop its VM, then press Try Again."
		if s, ok := a.State.Space(sp); ok {
			hand = "Stop its VM from a terminal: limactl stop --force " + a.vmSpec(s, nil).Name + ", then press Try Again."
		}
		return engineWay{hand: hand}
	}
	name, _, _ := a.engineWords(key)
	return engineRestartWay(a.State.LocalOS, name, key)
}

func (a *App) silentKeys(now time.Time) map[string]bool {
	keys := map[string]bool{}
	for key := range a.engines.silentSince {
		keys[key] = true
	}
	for _, c := range a.perfStore().EngineCallsUnderWay() {
		if now.Sub(c.Began) < core.EngineSilentAfter {
			continue
		}
		if key := a.engineKeyOfCall(c.Engine); key != "" {
			keys[key] = true
		}
	}
	return keys
}

func (a *App) engineKeyOfCall(engine string) string {
	key, best := "", 0
	try := func(k, name string) {
		if name != "" && len(name) > best && (engine == name || strings.HasPrefix(engine, name+" ")) {
			key, best = k, len(name)
		}
	}
	for _, f := range a.State.Engines {
		try(f.Key, f.Name)
	}
	for _, e := range a.sbx.detection.Engines {
		try(e.Endpoint, e.Name)
	}
	return key
}

func (a *App) engineWaitedSince(key string) (time.Time, bool) {
	var t time.Time
	ok := false
	take := func(at time.Time) {
		if !ok || at.Before(t) {
			t, ok = at, true
		}
	}
	for _, h := range a.engines.held {
		if h.key == key && !h.at.IsZero() {
			take(h.at)
		}
	}
	for _, c := range a.perfStore().EngineCallsUnderWay() {
		if a.engineKeyOfCall(c.Engine) == key {
			take(c.Began)
		}
	}
	return t, ok
}

func (a *App) enginePanes(key string) (panes, held []core.ID) {
	for id, c := range a.sbx.containers {
		if c.engine != nil && c.engine.Endpoint() == key {
			panes = append(panes, id)
		}
	}
	for id, h := range a.engines.held {
		if h.key == key {
			panes = append(panes, id)
			held = append(held, id)
		}
	}
	if id, ok := strings.CutPrefix(key, "remenv:"); ok {
		panes = append(panes, a.remEnvDockerPanes(core.ID(id))...)
	}
	closed := func(id core.ID) bool { _, _, _, ok := a.State.Pane(id); return !ok }
	panes, held = slices.DeleteFunc(panes, closed), slices.DeleteFunc(held, closed)
	slices.Sort(panes)
	slices.Sort(held)
	return slices.Compact(panes), held
}

func (a *App) noteSilentEngines(now time.Time) {
	for key, since := range a.engines.silentSince {
		f, _ := a.State.Engine(key)
		if f.Down() {
			continue
		}
		waited, waits := a.engineWaitedSince(key)
		panes, held := a.enginePanes(key)
		if f.Silent == nil && (!waits || now.Sub(waited) < core.EngineSilentAfter) {
			continue
		}
		if f.Silent != nil && !waits && len(panes) == 0 {
			a.apply(now, core.EngineAnswers{Key: key})
			continue
		}
		way := a.engineWayOf(key)
		if f.Silent != nil && slices.Equal(f.Silent.Panes, panes) && slices.Equal(f.Silent.Held, held) {
			continue
		}
		name, app, remEnv := a.engineWords(key)
		a.apply(now, core.EngineSilent{Key: key, Name: name, App: app, RemEnv: remEnv, Since: since,
			Panes: panes, Held: held, CanRestart: way.quit != nil, Hand: way.hand, QuitHand: way.quitHand})
	}
}

func (a *App) engineAnswered(now time.Time, key string) {
	delete(a.engines.silentSince, key)
	if f, ok := a.State.Engine(key); ok && f.Silent != nil && !f.Silent.Quitting {
		a.apply(now, core.EngineAnswers{Key: key})
	}
}

func (a *App) restartEngine(key string) {
	a.engines.init()
	way := a.engineWayOf(key)
	if way.quit == nil {
		a.apply(a.now(), core.EngineDidntQuit{Key: key})
		return
	}
	a.engines.restarting[key] = way
	ping := a.enginePing(key)
	progs := a.programs()
	wait := cmp.Or(a.engines.quitWait, core.EngineQuitWait)
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), wait)
		defer cancel()
		_ = progs.Command(ctx, way.quit[0], way.quit[1:]...).Run()
		quit := false
		for ctx.Err() == nil {
			pctx, pcancel := context.WithTimeout(ctx, engineCheckTimeout)
			err := ping(pctx)
			pcancel()
			if err != nil && !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, errRemEnvUnreachable) {
				quit = true
				break
			}
			select {
			case <-ctx.Done():
			case <-time.After(250 * time.Millisecond):
			}
		}
		a.post(func() { a.engineQuitDone(key, quit) })
	})
}

func (a *App) engineQuitDone(key string, quit bool) {
	now := a.now()
	if !quit {
		delete(a.engines.restarting, key)
		a.apply(now, core.EngineDidntQuit{Key: key})
		return
	}
	if f, ok := a.State.Engine(key); ok && f.Down() {
		return
	}
	a.engineStopFor(now, key, false, true)
}

func (a *App) startEngineBy(key string, cmd []string) {
	progs := a.programs()
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
		defer cancel()
		if err := progs.Command(ctx, cmd[0], cmd[1:]...).Run(); err != nil {
			a.post(func() { a.engines.lastErr[key] = err.Error() })
		}
		a.post(func() {
			a.RefreshSandboxDetection()
			a.checkEngine(key)
		})
	})
}

func (a *App) silentEngines() []core.EngineFact {
	var out []core.EngineFact
	for _, f := range a.State.Engines {
		if f.Silent != nil && !f.Down() {
			out = append(out, f)
		}
	}
	return out
}

func (a *App) silentEngineRow(sc toolScope, row core.ApprovalItem, p map[string]string, silent []core.EngineFact) (core.ApprovalItem, error, bool) {
	name := strings.TrimSpace(p["engine"])
	var f core.EngineFact
	switch i := slices.IndexFunc(silent, func(f core.EngineFact) bool { return strings.EqualFold(f.Name, name) || f.Key == name }); {
	case i >= 0:
		f = silent[i]
	case name != "" && p["action"] != engineRestartAction:
		return row, nil, false
	case name != "":
		var names []string
		for _, f := range silent {
			names = append(names, f.Name)
		}
		return row, errors.New("no Docker engine that doesn't answer is called " + name + ": " + strings.Join(names, ", ")), true
	case len(silent) == 0:
		return row, errors.New("every Docker engine bento's agents run in answers: there is nothing to restart"), true
	case len(silent) > 1:
		return row, errors.New("several engines don't answer: name one in engine"), true
	default:
		f = silent[0]
	}
	p["agent"], p["engine_key"], p["silent"] = "", f.Key, "true"
	if ag, ok := a.State.AgentForPane(sc.pane); ok {
		p["agent"] = string(ag.ID)
	}
	agents, shells := a.State.EngineSilentWaiting(f)
	waits := core.EngineSilentBody(agents, shells)
	if p["action"] == engineRestartAction {
		if !f.Silent.CanRestart {
			return row, errors.New("bento can't restart " + f.Name + ": " + f.Silent.Hand), true
		}
		row.Title, row.Verb = core.RestartEngineTitle(f, agents, shells), core.RestartEngineLabel(f, agents, shells)
		row.Detail = core.RestartEngineMessage(f)
		return row, nil, true
	}
	row.Title, row.Verb, row.Detail = "Ask "+f.Name+" again", "Try Again", f.Name+" doesn't answer; "+strings.TrimSuffix(strings.ToLower(waits[:1])+waits[1:], ".")
	return row, nil, true
}
