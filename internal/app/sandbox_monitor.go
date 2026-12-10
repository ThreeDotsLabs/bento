package app

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

const PerfPingEvery = 5 * time.Second

type monitorState struct {
	containers map[core.ID]*containerWatch
	engines    map[string]*engineWatch
	names      map[string]string
}

func (a *App) noteEngine(eng sandbox.Engine, name string) {
	if name == "" {
		return
	}
	if a.perf.monitor.names == nil {
		a.perf.monitor.names = map[string]string{}
	}
	a.perf.monitor.names[eng.Endpoint()] = name
}

type containerWatch struct {
	id      string
	cancel  context.CancelFunc
	latest  atomic.Pointer[sandbox.ContainerStats]
	topping atomic.Bool
}

type engineWatch struct {
	cancel      context.CancelFunc
	latency     atomic.Int64
	silentSince atomic.Int64
}

func (a *App) watchContainers() {
	if a.Perf == nil {
		return
	}
	m := &a.perf.monitor
	if m.containers == nil {
		m.containers = map[core.ID]*containerWatch{}
		m.engines = map[string]*engineWatch{}
	}
	for pane, c := range a.sbx.containers {
		w := m.containers[pane]
		if w != nil && w.id == c.id {
			a.wantTop(pane, w, c)
			continue
		}
		if w != nil {
			w.cancel()
		}
		mon, ok := sandbox.MonitorOf(c.engine)
		if !ok {
			continue
		}
		ctx, cancel := context.WithCancel(context.Background())
		w = &containerWatch{id: c.id, cancel: cancel}
		m.containers[pane] = w
		crash.Go("watching a container's memory", func() {
			wait := time.Second
			for {
				_ = mon.Stats(ctx, c.id, func(s sandbox.ContainerStats) {
					w.latest.Store(&s)
				})
				select {
				case <-ctx.Done():
					return
				case <-time.After(wait):
				}
				wait = min(2*wait, 30*time.Second)
			}
		})
		a.watchEngine(c.engine, mon)
	}
	for pane, w := range m.containers {
		if c, ok := a.sbx.containers[pane]; !ok || c.id != w.id {
			w.cancel()
			delete(m.containers, pane)
		}
	}
	a.Perf.SetEngine(a.runningEngine())
}

func (a *App) runningEngine() string {
	for _, c := range a.sbx.containers {
		if name := a.perf.monitor.names[c.engine.Endpoint()]; name != "" {
			return name
		}
		for _, e := range a.sbx.detection.Engines {
			if e.Endpoint == c.engine.Endpoint() {
				return e.Name
			}
		}
		if a.Sandbox.EngineInfo.Name != "" {
			return a.Sandbox.EngineInfo.Name
		}
	}
	return ""
}

func (a *App) watchEngine(eng sandbox.Engine, mon sandbox.Monitor) {
	m := &a.perf.monitor
	key := eng.Endpoint()
	if _, ok := m.engines[key]; ok {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	w := &engineWatch{cancel: cancel}
	m.engines[key] = w
	owner := a.State.Sandboxing.InstallID
	crash.Go("watching the sandbox engine", func() {
		labels := map[string]string{}
		if owner != "" {
			labels[sandbox.LabelOwner] = owner
		}
		for ctx.Err() == nil {
			_ = mon.Events(ctx, labels, func(e sandbox.ContainerEvent) {
				pane := core.ID(e.Labels[sandbox.LabelPane])
				switch e.Labels[sandbox.LabelKind] {
				case sandbox.KindAgent, sandbox.KindShell:
				default:
					pane = ""
				}
				if e.Action == "oom" && pane != "" {
					a.post(func() { a.recordOOM(e.At, pane) })
				}
			})
			if ctx.Err() == nil {
				a.post(func() { a.engineStreamClosed(key) })
			}
			select {
			case <-ctx.Done():
			case <-time.After(5 * time.Second):
			}
		}
	})
	crash.Go("pinging the sandbox engine", func() {
		t := time.NewTicker(PerfPingEvery)
		defer t.Stop()
		for {
			pctx, cancel := context.WithTimeout(ctx, engineCheckTimeout)
			d, err := mon.Ping(pctx)
			switch {
			case err == nil:
				w.latency.Store(int64(d))
				w.silentSince.Store(0)
			case errors.Is(err, context.DeadlineExceeded):
				w.silentSince.CompareAndSwap(0, a.now().UnixNano())
			default:
				w.silentSince.Store(0)
			}
			cancel()
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	})
}

func (a *App) recordOOM(at time.Time, pane core.ID) {
	o := perf.OOM{At: at, Pane: string(pane)}
	if _, wt, p, ok := a.State.Pane(pane); ok {
		o.Worktree, o.Program = wt.Branch, string(p.Kind)
	}
	if w := a.perf.monitor.containers[pane]; w != nil {
		if s := w.latest.Load(); s != nil {
			o.Limit = s.MemoryLimit
		}
	}
	a.perfStore().AddOOM(o)
	a.PerfEvent(at, "out of memory", o.Worktree)
	a.noteMemoryKill(at, o)
}

func (a *App) wantTop(pane core.ID, w *containerWatch, c sandboxContainer) {
	if !a.Perf.TreeWanted(string(pane)) || !w.topping.CompareAndSwap(false, true) {
		return
	}
	mon, ok := sandbox.MonitorOf(c.engine)
	if !ok {
		w.topping.Store(false)
		return
	}
	sampler := a.Perf
	crash.Go("reading a sandbox's processes", func() {
		defer w.topping.Store(false)
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		procs, err := mon.Top(ctx, c.id)
		if err != nil {
			return
		}
		out := make([]perf.Process, 0, len(procs))
		for _, p := range procs {
			out = append(out, perf.Process{Pid: p.Pid, Name: p.Name, Memory: p.RSS, CPUTime: p.CPU})
		}
		sampler.SetTree(string(pane), out)
	})
}

func (a *App) containerOf(pane core.ID) *perf.ContainerCounters {
	w := a.perf.monitor.containers[pane]
	if w == nil {
		return nil
	}
	s := w.latest.Load()
	if s == nil {
		return nil
	}
	return &perf.ContainerCounters{
		Read: s.Read, CPU: s.CPU, Memory: s.Memory, MemoryLimit: s.MemoryLimit, Pids: s.Pids, PidsLimit: s.PidsLimit,
		Periods: s.Periods, Throttled: s.Throttled, NetRx: s.NetRx, NetTx: s.NetTx,
		DiskRead: s.DiskRead, DiskWrite: s.DiskWrite,
	}
}

func (a *App) engineLatency() time.Duration {
	for _, w := range a.perf.monitor.engines {
		if d := w.latency.Load(); d > 0 {
			return time.Duration(d)
		}
	}
	return 0
}

func (a *App) engineSilentFor(now time.Time) time.Duration {
	for _, w := range a.perf.monitor.engines {
		if since := w.silentSince.Load(); since != 0 {
			return max(now.Sub(time.Unix(0, since)), 0)
		}
	}
	return 0
}

func (a *App) stopMonitors() {
	for _, w := range a.perf.monitor.containers {
		w.cancel()
	}
	for _, w := range a.perf.monitor.engines {
		w.cancel()
	}
}
