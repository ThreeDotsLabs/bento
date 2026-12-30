package app

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/detect"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

type startsAsked map[core.ID]startAsk

type startAsk struct {
	actor   analytics.Actor
	restart bool
}

func (a *App) askRestart(paneID core.ID) {
	if a.startsAsked == nil {
		a.startsAsked = startsAsked{}
	}
	a.startsAsked[paneID] = startAsk{actor: cmp.Or(a.actor, analytics.Bento), restart: true}
}

func (a *App) startAsker(paneID core.ID, goesOn bool) {
	t := a.starts[paneID]
	ask, asked := a.startsAsked[paneID]
	delete(a.startsAsked, paneID)
	switch {
	case t == nil:
	case asked:
		t.actor, t.restart = ask.actor, ask.restart
	case goesOn && t.actor != 0:
	default:
		t.actor, t.restart = cmp.Or(a.actor, analytics.Bento), false
	}
}

func (a *App) startBy(paneID core.ID) analytics.Actor {
	if t := a.starts[paneID]; t != nil && t.actor != 0 {
		return t.actor
	}
	return cmp.Or(a.actor, analytics.Bento)
}

func (a *App) startAskedBy(paneID core.ID) (analytics.Actor, bool) {
	restart := false
	if t := a.starts[paneID]; t != nil {
		restart = t.restart
	}
	return a.startBy(paneID), restart
}

func (a *App) agentUp(now time.Time, p core.Pane) {
	if a.onRemEnv(p.ID) || a.trying(p.ID) {
		return
	}
	actor, restart := analytics.Bento, false
	if t := a.starts[p.ID]; t != nil {
		actor, restart = cmp.Or(t.actor, analytics.Bento), t.restart
	}
	took := now.Sub(p.Starting.Began)
	if p.Starting.Wake {
		a.Analytics.Took(took, func(t *reportpb.Timings) *reportpb.Spread { return t.AgentWake })
		return
	}
	a.Analytics.Took(took, func(t *reportpb.Timings) *reportpb.Spread { return t.AgentStart })
	ag, _ := a.State.AgentForPane(p.ID)
	program, where := startedProgram(ag.Name), a.startedIn(p.Sandbox)
	a.Analytics.CountBy(actor, func(u *reportpb.Usage) {
		program(u)
		where(u)
	})
	if restart {
		a.Analytics.CountBy(actor, func(u *reportpb.Usage) { u.Agents.Restart.Ok++ })
	}
	a.waitReady(now, p, actor, p.Starting.Began)
}

func startedProgram(name string) func(*reportpb.Usage) {
	switch core.AgentKind(name) {
	case core.AgentClaude:
		return func(u *reportpb.Usage) { u.Agents.Started.Agent.ClaudeCode++ }
	case core.AgentCodex:
		return func(u *reportpb.Usage) { u.Agents.Started.Agent.Codex++ }
	case core.AgentOpencode:
		return func(u *reportpb.Usage) { u.Agents.Started.Agent.Opencode++ }
	}
	return func(u *reportpb.Usage) { u.Agents.Started.Agent.OtherAgent++ }
}

func (a *App) startedIn(ps core.PaneSandbox) func(*reportpb.Usage) {
	if ps.Unsandboxed {
		return func(u *reportpb.Usage) { u.Agents.Started.Sandbox.None++ }
	}
	switch ps.Type {
	case core.SandboxNone:
		return func(u *reportpb.Usage) { u.Agents.Started.Sandbox.None++ }
	case core.SandboxMac:
		return func(u *reportpb.Usage) { u.Agents.Started.Sandbox.MacSandbox++ }
	case core.SandboxDocker:
		return func(u *reportpb.Usage) { u.Agents.Started.Sandbox.Docker++ }
	case core.SandboxVM:
		return func(u *reportpb.Usage) { u.Agents.Started.Sandbox.Vm++ }
	}
	a.Analytics.Bug()
	return func(*reportpb.Usage) {}
}

func (a *App) agentStartFailed(paneID core.ID, err error) {
	_, wt, p, ok := a.State.Pane(paneID)
	if !ok || p.Kind != core.PaneAgent || wt.RemEnv != "" || a.trying(paneID) {
		return
	}
	restart := false
	if t := a.starts[paneID]; t != nil {
		restart = t.restart
	}
	a.countStartFailed(a.startBy(paneID), restart, err, 2)
}

func (a *App) startFailed(actor analytics.Actor, restart bool, err error) {
	a.countStartFailed(actor, restart, err, 1)
}

func (a *App) countStartFailed(actor analytics.Actor, restart bool, err error, up int) {
	if _, named := analytics.FailureOf(err); !named {
		a.Analytics.CountBy(actor, func(u *reportpb.Usage) { u.Agents.StartFailed.Other++ })
	}
	a.Analytics.ErrorFrom(analytics.WithActor(context.Background(), actor), err, up)
	if restart {
		a.Analytics.CountBy(actor, func(u *reportpb.Usage) { u.Agents.Restart.Failed++ })
	}
}

func (a *App) startEnding(paneID core.ID) (actor analytics.Actor, restart, ok bool) {
	actor, restart = a.startAskedBy(paneID)
	st, under := a.startOf(paneID)
	return actor, restart, under && st.Active() && !a.onRemEnv(paneID)
}

func startExit(code int, s *session) error {
	err := fmt.Errorf("its program ended with exit %d before it drew", code)
	if exitedMissing(code, s) {
		return notInstalled(err)
	}
	return err
}

func exitedMissing(code int, s *session) bool {
	if code == 127 {
		return true
	}
	if t := s.terminal(); t != nil {
		if _, startErr := t.Exited(); term.IsMissingProgram(startErr) {
			return true
		}
	}
	return false
}

func notInstalled(err error) error {
	return analytics.WrapFailure(err, func(u *reportpb.Usage) { u.Agents.StartFailed.NotInstalled++ })
}

func notInSandbox(err error) error {
	return analytics.WrapFailure(err, func(u *reportpb.Usage) { u.Agents.StartFailed.NotInSandbox++ })
}

func accountCantBeUsed(err error) error {
	return analytics.WrapFailure(err, func(u *reportpb.Usage) { u.Agents.StartFailed.AccountCantBeUsed++ })
}

func (a *App) sandboxUp(s *sandboxStart, now time.Time) {
	took := now.Sub(s.began)
	switch s.sb.Type {
	case core.SandboxMac:
		a.Analytics.CountBy(s.actor, func(u *reportpb.Usage) { u.Sandboxes.Started.MacSandbox++ })
		a.Analytics.Took(took, func(t *reportpb.Timings) *reportpb.Spread { return t.SandboxStartMac })
	case core.SandboxDocker:
		a.Analytics.CountBy(s.actor, func(u *reportpb.Usage) { u.Sandboxes.Started.Docker++ })
		a.Analytics.Took(took, func(t *reportpb.Timings) *reportpb.Spread { return t.SandboxStartDocker })
	case core.SandboxVM:
		a.Analytics.CountBy(s.actor, func(u *reportpb.Usage) { u.Sandboxes.Started.Vm++ })
		a.Analytics.Took(took, func(t *reportpb.Timings) *reportpb.Spread { return t.SandboxStartVm })
	case core.SandboxNone:
		a.Analytics.Bug()
	}
}

func (a *App) sandboxFailed(s *sandboxStart, err error) {
	if _, named := analytics.FailureOf(err); !named {
		a.Analytics.CountBy(s.actor, func(u *reportpb.Usage) { u.Sandboxes.StartFailed.Other++ })
	}
	a.Analytics.Error(analytics.WithActor(context.Background(), s.actor), err)
	if s.kind == sandbox.KindAgent {
		a.Analytics.CountBy(s.actor, func(u *reportpb.Usage) { u.Agents.StartFailed.SandboxDidntStart++ })
		if s.restart {
			a.Analytics.CountBy(s.actor, func(u *reportpb.Usage) { u.Agents.Restart.Failed++ })
		}
	}
}

func imageUserFailed(err error) error {
	return analytics.WrapFailure(err, func(u *reportpb.Usage) { u.Sandboxes.StartFailed.ImageUserFailed++ })
}

func engineProblem(det detect.Detection) func(*reportpb.Usage) {
	for _, e := range det.Engines {
		if e.TooOld {
			return func(u *reportpb.Usage) { u.Sandboxes.StartFailed.EngineTooOld++ }
		}
	}
	for _, e := range det.Engines {
		if e.Denied {
			return func(u *reportpb.Usage) { u.Sandboxes.StartFailed.EngineDenied++ }
		}
	}
	for _, e := range det.Engines {
		if !e.Running {
			return func(u *reportpb.Usage) { u.Sandboxes.StartFailed.EngineNotRunning++ }
		}
	}
	if len(det.Engines) == 0 {
		return func(u *reportpb.Usage) { u.Sandboxes.StartFailed.NoContainerEngine++ }
	}
	return func(u *reportpb.Usage) { u.Sandboxes.StartFailed.Other++ }
}

func (a *App) trackStartAsks(now time.Time, e core.Event) {
	switch ev := e.(type) {
	case core.TabClosed:
		for _, id := range ev.PaneIDs {
			a.leftUnprompted(now, id)
			delete(a.startsAsked, id)
			delete(a.movesAsked, id)
			delete(a.readyWaits, id)
		}
	case core.PaneClosed:
		a.leftUnprompted(now, ev.PaneID)
		delete(a.startsAsked, ev.PaneID)
		delete(a.movesAsked, ev.PaneID)
		delete(a.readyWaits, ev.PaneID)
	case core.PaneRestartRequested:
		if _, _, p, ok := a.State.Pane(ev.PaneID); ok && p.Kind == core.PaneAgent {
			a.askRestart(ev.PaneID)
			a.countRestartCause(ev.Cause, ev.From)
		}
	}
}

func (a *App) countAgentEvent(e core.Event) {
	switch ev := e.(type) {
	case core.AgentMovedToAccount:
		a.countMove(ev)
	case core.TabClosed:
		if n := len(ev.AgentIDs); n > 0 {
			a.count(func(u *reportpb.Usage) { u.Agents.Closed += uint32(n) })
		}
	case core.PaneClosed:
		if ev.AgentID != "" {
			a.count(func(u *reportpb.Usage) { u.Agents.Closed++ })
		}
	case core.AgentStatusChanged:
		if (ev.From == core.Working || ev.From == core.Blocked) && (ev.To == core.Done || ev.To == core.Idle) {
			a.Analytics.CountBy(analytics.Bento, func(u *reportpb.Usage) { u.Agents.TurnsFinished++ })
			if ag, ok := a.State.Agent(ev.AgentID); ok {
				if _, _, p, ok := a.State.Pane(ag.PaneID); ok && p.Kind == core.PaneAgent {
					a.Analytics.AgentTurnFinished()
				}
			}
		}
	}
}

func (a *App) sleptAuto(now time.Time, n int) {
	if n == 0 {
		return
	}
	if a.memoryPressure(now) == "critical" {
		a.count(func(u *reportpb.Usage) { u.Agents.PutToSleep.ShortOfMemory += uint32(n) })
		return
	}
	a.count(func(u *reportpb.Usage) { u.Agents.PutToSleep.Idle += uint32(n) })
}

func (a *App) agentTab(id core.ID) bool {
	_, _, t, ok := a.tabWhere(allSpaces, id)
	return ok && slices.ContainsFunc(t.Panes, func(p core.Pane) bool { return p.Kind == core.PaneAgent })
}

func (a *App) countBlock(kind core.BlockKind) {
	switch kind {
	case core.BlockAddress:
		a.count(func(u *reportpb.Usage) { u.Sandboxes.Blocked.Address++ })
	case core.BlockCommand:
		a.count(func(u *reportpb.Usage) { u.Sandboxes.Blocked.Command++ })
	case core.BlockMemory:
		a.count(func(u *reportpb.Usage) { u.Sandboxes.Blocked.MemoryRanOut++ })
	default:
		a.Analytics.Bug()
	}
}
