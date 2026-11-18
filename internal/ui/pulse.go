package ui

import (
	"math"
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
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

func (u *UI) PingPulse(gtx layout.Context, p core.Ping) float32 {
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
		level = max(level, u.PingPulse(gtx, p))
	}
	return level
}

func (u *UI) AgentPulse(id core.ID, s core.Status) func(layout.Context) float32 {
	return func(gtx layout.Context) float32 {
		return u.pulseOf(gtx, s, func(a core.Agent) bool { return a.ID == id })
	}
}

func (u *UI) tabPulse(tabID core.ID, s core.Status) func(layout.Context) float32 {
	return func(gtx layout.Context) float32 {
		return u.pulseOf(gtx, s, func(a core.Agent) bool { return a.TabID == tabID })
	}
}

func (u *UI) WorktreePulse(wtID core.ID, s core.Status) func(layout.Context) float32 {
	return func(gtx layout.Context) float32 {
		return u.pulseOf(gtx, s, func(a core.Agent) bool { return a.WorktreeID == wtID })
	}
}

func (u *UI) SpacePulse(spID core.ID, s core.Status) func(layout.Context) float32 {
	return func(gtx layout.Context) float32 {
		return u.pulseOf(gtx, s, func(a core.Agent) bool { return a.SpaceID == spID })
	}
}

func (u *UI) ConciergePulse(gtx layout.Context) float32 {
	var level float32
	for _, p := range u.state.Pings {
		if p.Concierge {
			level = max(level, u.PingPulse(gtx, p))
		}
	}
	return level
}

func (u *UI) PulsedDot(gtx layout.Context, s core.Status, none bool, of uiview.PulseOf) layout.Dimensions {
	var level float32
	switch {
	case of.Agent != "":
		level = u.pulseOf(gtx, s, func(a core.Agent) bool { return a.ID == of.Agent })
	case of.Worktree != "":
		level = u.pulseOf(gtx, s, func(a core.Agent) bool { return a.WorktreeID == of.Worktree })
	case of.Space != "":
		level = u.pulseOf(gtx, s, func(a core.Agent) bool { return a.SpaceID == of.Space })
	}
	return u.dotPulsing(gtx, s, none, theme.Dot, level)
}
