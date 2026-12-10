package app

import (
	"fmt"
	"runtime"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

const (
	MeasureIdleAfter  = 5 * time.Minute
	MeasureCheckEvery = 5 * time.Second
	MeasureRetryAfter = 6 * time.Hour
)

func (a *App) MeasureWhenIdle(spaceID core.ID) {
	a.sbx.measure.wanted, a.sbx.measure.idleSince = spaceID, time.Time{}
}

func (a *App) MeasureBusy() string { return a.busyReason(false) }

func (a *App) busyReason(running bool) string {
	for _, ag := range a.State.Agents {
		if ag.Status == core.Working {
			return "an agent is working"
		}
	}
	mac := a.sbx.measure.mac
	a.readMac(a.now())
	if mac.at.IsZero() {
		return "bento hasn't read the Mac's load yet"
	}
	if !mac.onPower {
		return "the Mac is on battery"
	}
	cpus := a.macCPUs()
	limit := float64(cpus) / 4
	if running {
		limit = float64(cpus)
	}
	if load := mac.load; load >= limit {
		return fmt.Sprintf("the Mac is busy (load %.0f on %d CPUs)", load, cpus)
	}
	return ""
}

func (a *App) tickMeasure(now time.Time) {
	m := &a.sbx.measure
	if !a.Sandbox.AutoMeasure || now.Before(m.nextCheck) {
		return
	}
	m.nextCheck = now.Add(MeasureCheckEvery)
	if m.state.Running {
		if m.auto && m.cancel != nil {
			if why := a.busyReason(true); why != "" {
				m.stopped = "Stopped by itself: " + why + ". bento measures again once the Mac is idle."
				m.cancel()
			}
		}
		return
	}
	sp, ok := a.measureTarget(now)
	if !ok || a.busyReason(false) != "" {
		m.idleSince = time.Time{}
		return
	}
	if m.idleSince.IsZero() {
		m.idleSince = now
		return
	}
	if now.Sub(m.idleSince) < MeasureIdleAfter {
		return
	}
	m.idleSince, m.wanted = time.Time{}, ""
	a.startMeasure(sp.ID, a.measurableTypes(sp), true)
}

func (a *App) nextMeasureCheck() (time.Time, bool) {
	if !a.Sandbox.AutoMeasure {
		return time.Time{}, false
	}
	return a.sbx.measure.nextCheck, !a.sbx.measure.nextCheck.IsZero()
}

func (a *App) measureTarget(now time.Time) (core.Space, bool) {
	m := &a.sbx.measure
	if m.wanted != "" {
		return a.State.Space(m.wanted)
	}
	if now.Before(m.retryAt) {
		return core.Space{}, false
	}
	usable := func(sp core.Space) bool { return sp.Sandbox.On() && len(sp.Worktrees) > 0 }
	last := a.State.Sandboxing.Measured
	if last == nil {
		if sp, ok := a.State.Space(a.State.ActiveSpaceID); ok && usable(sp) {
			return sp, true
		}
		for _, sp := range a.State.Spaces {
			if usable(sp) {
				return sp, true
			}
		}
		return core.Space{}, false
	}
	sp, ok := a.State.Space(last.SpaceID)
	if !ok {
		sp, ok = a.State.SpaceByName(last.SpaceName)
	}
	if !ok || !usable(sp) {
		return core.Space{}, false
	}
	if last.Key == "" || last.Key != sandbox.Key(sp.Sandbox) {
		return sp, true
	}
	return core.Space{}, false
}

func (a *App) measurableTypes(sp core.Space) []core.SandboxType {
	var out []core.SandboxType
	for _, t := range []core.SandboxType{core.SandboxMac, core.SandboxDocker, core.SandboxVM} {
		if !sandbox.Implemented(t) {
			continue
		}
		switch t {
		case core.SandboxMac:
			if a.sbx.detected && a.sbx.detection.Mac.Available {
				out = append(out, t)
			}
		case core.SandboxVM:
			if a.limaThere(a.sbx.detection) && sp.Sandbox.Type == core.SandboxVM {
				out = append(out, t)
			}
		case core.SandboxDocker:
			if a.Sandbox.Engine != nil {
				out = append(out, t)
				continue
			}
			if e, ok := a.sbx.detection.Engine(a.State.Sandboxing.Engine); ok && e.Usable() {
				out = append(out, t)
			}
		}
	}
	return out
}

func (a *App) macLoad() float64 {
	if a.Sandbox.Load != nil {
		return a.Sandbox.Load()
	}
	return a.remEnvFacts().loadAverage()
}

func (a *App) macCPUs() int {
	if a.Sandbox.CPUs > 0 {
		return a.Sandbox.CPUs
	}
	return runtime.NumCPU()
}

type macReading struct {
	onPower bool
	load    float64
	at      time.Time
	reading bool
}

func (a *App) readMac(now time.Time) {
	m := &a.sbx.measure.mac
	if m.reading || !m.at.IsZero() && now.Sub(m.at) < MeasureCheckEvery {
		return
	}
	m.reading = true
	a.background(func() {
		onPower, load := a.macOnPower(), a.macLoad()
		a.post(func() {
			m.onPower, m.load, m.at, m.reading = onPower, load, a.now(), false
		})
	})
}

func (a *App) macOnPower() bool {
	if a.Sandbox.OnPower != nil {
		return a.Sandbox.OnPower()
	}
	return a.remEnvFacts().onPower()
}
