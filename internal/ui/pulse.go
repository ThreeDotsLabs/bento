package ui

import (
	"math"
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const pulseFrame = 50 * time.Millisecond

func pulseLevel(since time.Duration, reduce bool) float32 {
	if since < 0 || since >= core.PingPulse {
		return 0
	}
	if reduce {
		return 1
	}
	phase := float64(since%time.Second) / float64(time.Second)
	return float32((1 + math.Cos(2*math.Pi*phase)) / 2)
}

func (u *UI) pingPulse(gtx layout.Context, p core.Ping) float32 {
	if u.state.Settings.PulseOff {
		return 0
	}
	since := gtx.Now.Sub(p.At)
	level := pulseLevel(since, u.reduceMotion)
	if since < 0 || since >= core.PingPulse {
		return level
	}
	next := gtx.Now.Add(pulseFrame)
	if u.reduceMotion {
		next = p.At.Add(core.PingPulse)
	}
	gtx.Execute(op.InvalidateCmd{At: next})
	return level
}

func (u *UI) pulseOf(gtx layout.Context, s core.Status, match func(core.Agent) bool) float32 {
	var level float32
	for _, p := range u.state.Pings {
		if p.AgentID == "" || p.Status() != s {
			continue
		}
		ag, ok := u.state.Agent(p.AgentID)
		if !ok || !match(ag) {
			continue
		}
		level = max(level, u.pingPulse(gtx, p))
	}
	return level
}

func (u *UI) agentPulse(id core.ID, s core.Status) func(layout.Context) float32 {
	return func(gtx layout.Context) float32 {
		return u.pulseOf(gtx, s, func(a core.Agent) bool { return a.ID == id })
	}
}

func (u *UI) tabPulse(tabID core.ID, s core.Status) func(layout.Context) float32 {
	return func(gtx layout.Context) float32 {
		return u.pulseOf(gtx, s, func(a core.Agent) bool { return a.TabID == tabID })
	}
}

func (u *UI) worktreePulse(wtID core.ID, s core.Status) func(layout.Context) float32 {
	return func(gtx layout.Context) float32 {
		return u.pulseOf(gtx, s, func(a core.Agent) bool { return a.WorktreeID == wtID })
	}
}

func (u *UI) spacePulse(spID core.ID, s core.Status) func(layout.Context) float32 {
	return func(gtx layout.Context) float32 {
		return u.pulseOf(gtx, s, func(a core.Agent) bool { return a.SpaceID == spID })
	}
}

func (u *UI) conciergePulse(gtx layout.Context) float32 {
	var level float32
	for _, p := range u.state.Pings {
		if p.Concierge {
			level = max(level, u.pingPulse(gtx, p))
		}
	}
	return level
}
