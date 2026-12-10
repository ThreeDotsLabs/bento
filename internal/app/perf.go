package app

import (
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/perf"
)

const PerfTerminalPoll = time.Second

type perfState struct {
	terminals atomic.Pointer[[]perf.Terminal]
	reading   atomic.Bool
	next      time.Time
	waits     startWaits
	monitor   monitorState
	heat      perf.HeatSettings
	heatSet   bool
	keep      int
}

func (a *App) Terminals() []perf.Terminal {
	if t := a.perf.terminals.Load(); t != nil {
		return *t
	}
	return nil
}

func (a *App) tickPerf(now time.Time) {
	if a.Perf == nil || now.Before(a.perf.next) {
		return
	}
	a.perf.next = now.Add(PerfTerminalPoll)
	a.followHeatSettings()
	a.watchContainers()
	a.Perf.SetEngineLatency(a.engineLatency())
	a.Perf.SetEngineSilent(a.engineSilentFor(now))
	if !a.perf.reading.CompareAndSwap(false, true) {
		return
	}
	list, costs := a.liveTerminals()
	a.background(func() {
		defer a.perf.reading.Store(false)
		for i, fill := range costs {
			fill(&list[i])
		}
		a.perf.terminals.Store(&list)
	})
}

func (a *App) nextPerfSample() (time.Time, bool) {
	if a.Perf == nil || !a.PerfVisible || a.perf.next.IsZero() {
		return time.Time{}, false
	}
	return a.perf.next, true
}

func (a *App) liveTerminals() (out []perf.Terminal, costs []func(*perf.Terminal)) {
	out = make([]perf.Terminal, 0, a.sessions.len()+1)
	for id, s := range a.sessions.each() {
		if s.exited || !s.live() {
			continue
		}
		t := perf.Terminal{ID: string(id)}
		if sp, wt, pane, ok := a.State.Pane(id); ok {
			t.Space, t.Worktree = sp.Name, wt.Branch
			t.SpaceID, t.WorktreeID = string(sp.ID), string(wt.ID)
			t.Program = paneProgram(pane, s)
		}
		t.Container = a.containerOf(id)
		out, costs = append(out, t), append(costs, terminalCost(s))
	}
	for _, t := range a.serviceTerminals() {
		out, costs = append(out, t), append(costs, func(*perf.Terminal) {})
	}
	if s := a.conc.session; s != nil && !s.exited && s.live() {
		t := perf.Terminal{ID: string(core.CallerConcierge), Space: "Concierge", Program: "claude"}
		out, costs = append(out, t), append(costs, terminalCost(s))
	}
	return out, costs
}

func paneProgram(pane core.Pane, s *session) string {
	if s.foreground != "" {
		return s.foreground
	}
	if pane.Name != "" {
		return pane.Name
	}
	return string(pane.Kind)
}

func terminalCost(s *session) func(*perf.Terminal) {
	if run := s.run; run != nil {
		return func(t *perf.Terminal) {
			c := run.Cost()
			t.Pid, t.EmuCPU, t.OutBytes, t.ScrollbackLines, t.Cols = c.Pid, c.Emulation, c.Output, c.ScrollbackLines, c.Cols
		}
	}
	term := s.term
	return func(t *perf.Terminal) {
		t.Pid = term.Pid()
		t.EmuCPU, t.OutBytes = term.Cost()
		t.ScrollbackLines, t.Cols = term.Scrollback()
	}
}

func (a *App) PerfEvent(now time.Time, name, detail string) {
	if a.Perf == nil {
		return
	}
	a.Perf.Store().AddEvent(now, name, detail)
}

func (a *App) serviceTerminals() []perf.Terminal {
	a.sbx.svcMu.Lock()
	defer a.sbx.svcMu.Unlock()
	out := make([]perf.Terminal, 0, len(a.sbx.services))
	for key, p := range a.sbx.services {
		if p.exited || p.cmd == nil || p.cmd.Process == nil {
			continue
		}
		spaceID, name, _ := strings.Cut(key, "\x00")
		t := perf.Terminal{ID: "service:" + key, Worktree: "service", Program: name, Pid: p.cmd.Process.Pid}
		if sp, ok := a.State.Space(core.ID(spaceID)); ok {
			t.Space = sp.Name
			t.SpaceID = string(sp.ID)
		}
		out = append(out, t)
	}
	return out
}

func (a *App) followHeatSettings() {
	p := a.State.Settings.Perf
	if p.Keep > 0 && p.Keep != a.perf.keep {
		a.perf.keep = p.Keep
		a.Perf.Store().SetKeep(time.Duration(p.Keep) * time.Minute)
	}
	h := perf.HeatSettings{Threshold: p.HeatThreshold() * float64(runtime.NumCPU()), Busy: !p.BusyOff}
	if a.perf.heatSet && h == a.perf.heat {
		return
	}
	a.perf.heat, a.perf.heatSet = h, true
	a.Perf.Store().SetHeat(h)
}
