package app

import (
	"cmp"
	"context"
	"errors"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

func (a *App) onRemEnv(paneID core.ID) bool {
	_, wt, _, ok := a.State.Pane(paneID)
	return ok && wt.RemEnv != ""
}

func (a *App) remEnvStartCount(now time.Time, paneID core.ID, kind core.AgentKind, had string) func(id string, err error) {
	actor, restart := a.takeStartAsk(paneID)
	program := startedProgram(string(kind))
	var once sync.Once
	return func(id string, err error) {
		var cs *cancelledStart
		if err == nil && had != "" && id == had || errors.Is(err, errStartCancelled) || errors.As(err, &cs) {
			return
		}
		once.Do(func() {
			a.post(func() {
				if err != nil {
					a.countStartFailed(actor, restart, err, 1)
					return
				}
				a.Analytics.Took(a.now().Sub(now), func(t *reportpb.Timings) *reportpb.Spread { return t.AgentStartOnRemoteEnvironment })
				a.Analytics.CountBy(actor, func(u *reportpb.Usage) {
					program(u)
					u.Agents.Started.Sandbox.Docker++
					u.Agents.Started.OnRemoteEnvironment++
				})
				if restart {
					a.Analytics.CountBy(actor, func(u *reportpb.Usage) { u.Agents.Restart.Ok++ })
				}
				if _, _, p, ok := a.State.Pane(paneID); ok {
					a.waitReady(a.now(), p, actor, now)
				}
			})
		})
	}
}

func (a *App) takeStartAsk(paneID core.ID) (actor analytics.Actor, restart bool) {
	actor = cmp.Or(a.actor, analytics.Bento)
	if ask, ok := a.startsAsked[paneID]; ok {
		actor, restart = cmp.Or(ask.actor, analytics.Bento), ask.restart
		delete(a.startsAsked, paneID)
	}
	return actor, restart
}

func remEnvUnreachable(err error) error {
	return analytics.WrapFailure(err, func(u *reportpb.Usage) { u.Agents.StartFailed.RemoteEnvironmentUnreachable++ })
}

func countedRoad(road termRoad, ended func(id string, err error)) termRoad {
	if ended == nil {
		return road
	}
	fresh, waitFresh := road.fresh, road.waitFresh
	road.fresh = func(ctx context.Context) (remenv.API, func(), error) {
		api, release, err := fresh(ctx)
		if err != nil && waitFresh == nil {
			ended("", remEnvUnreachable(err))
		}
		return api, release, err
	}
	if known := road.knownDown; known != nil {
		road.knownDown = func() bool {
			down := known()
			if down {
				ended("", remEnvUnreachable(errReachKnownDown))
			}
			return down
		}
	}
	if waitFresh != nil {
		road.waitFresh = func(ctx context.Context) (remenv.API, func(), error) {
			api, release, err := waitFresh(ctx)
			switch {
			case errors.Is(err, errStartCancelled):
				ended("", err)
			case err != nil:
				ended("", remEnvUnreachable(err))
			}
			return api, release, err
		}
	}
	return road
}

func (a *App) countSetupEnded(count func(*reportpb.Usage), err error) {
	if err != nil {
		a.Analytics.Error(analytics.WithActor(context.Background(), analytics.You), analytics.WrapFailure(err, count))
		return
	}
	a.Analytics.CountBy(analytics.You, count)
}

var setupFailedAt = map[string]func(*reportpb.Usage){
	core.RemEnvStepServer:  func(u *reportpb.Usage) { u.RemoteEnvironments.SetUp.FailedAt.Server++ },
	core.RemEnvStepDocker:  func(u *reportpb.Usage) { u.RemoteEnvironments.SetUp.FailedAt.Docker++ },
	core.RemEnvStepSandbox: func(u *reportpb.Usage) { u.RemoteEnvironments.SetUp.FailedAt.Sandbox++ },
	core.RemEnvStepSignIn:  func(u *reportpb.Usage) { u.RemoteEnvironments.SetUp.FailedAt.SignIn++ },
}

func setupAt(m map[string]func(*reportpb.Usage), id string) func(*reportpb.Usage) {
	if f, ok := m[id]; ok {
		return f
	}
	return func(*reportpb.Usage) {}
}

var setupStoppedAt = map[string]func(*reportpb.Usage){
	core.RemEnvStepServer:  func(u *reportpb.Usage) { u.RemoteEnvironments.SetUp.StoppedAt.Server++ },
	core.RemEnvStepDocker:  func(u *reportpb.Usage) { u.RemoteEnvironments.SetUp.StoppedAt.Docker++ },
	core.RemEnvStepSandbox: func(u *reportpb.Usage) { u.RemoteEnvironments.SetUp.StoppedAt.Sandbox++ },
	core.RemEnvStepSignIn:  func(u *reportpb.Usage) { u.RemoteEnvironments.SetUp.StoppedAt.SignIn++ },
}

func (a *App) countRemEnvAdded(actor analytics.Actor, err error) {
	if err != nil {
		a.Analytics.Error(analytics.WithActor(context.Background(), actor), analytics.WrapFailure(err, func(u *reportpb.Usage) { u.RemoteEnvironments.RemoteEnvironmentsAdded.Failed++ }))
		return
	}
	a.Analytics.CountBy(actor, func(u *reportpb.Usage) { u.RemoteEnvironments.RemoteEnvironmentsAdded.Ok++ })
}

type remEnvRoute struct {
	went    func(*reportpb.Usage)
	took    func(*reportpb.Timings) *reportpb.Spread
	stopped func(*reportpb.Timings) *reportpb.Spread
}

func (a *App) routeOf(pane, remEnv core.ID) *remEnvRoute {
	_, own, _, ok := a.State.Pane(pane)
	if !ok || own.RemEnv == remEnv {
		return nil
	}
	switch {
	case own.RemEnv == "":
		return &remEnvRoute{went: func(u *reportpb.Usage) { u.RemoteEnvironments.AgentMoved.MacToRemoteEnvironment++ }, took: func(t *reportpb.Timings) *reportpb.Spread { return t.AgentMoveToRemoteEnvironment },
			stopped: func(t *reportpb.Timings) *reportpb.Spread { return t.AgentStoppedMovingToRemoteEnvironment }}
	case remEnv == "":
		return &remEnvRoute{went: func(u *reportpb.Usage) { u.RemoteEnvironments.AgentMoved.RemoteEnvironmentToMac++ }, took: func(t *reportpb.Timings) *reportpb.Spread { return t.AgentMoveToMac },
			stopped: func(t *reportpb.Timings) *reportpb.Spread { return t.AgentStoppedMovingToMac }}
	}
	return &remEnvRoute{went: func(u *reportpb.Usage) {
		u.RemoteEnvironments.AgentMoved.RemoteEnvironmentToRemoteEnvironmentThroughMac++
	}, took: func(t *reportpb.Timings) *reportpb.Spread { return t.AgentMoveRemoteEnvironmentToRemoteEnvironment },
		stopped: func(t *reportpb.Timings) *reportpb.Spread {
			return t.AgentStoppedMovingRemoteEnvironmentToRemoteEnvironment
		}}
}

func (a *App) stoppedFor(now time.Time, run *continueRun) {
	if run.route == nil || run.stopTimed || run.stoppedAt.IsZero() || !run.pc.Moves || run.pc.Along != "" {
		return
	}
	run.stopTimed = true
	a.Analytics.Took(now.Sub(run.stoppedAt), run.route.stopped)
}

func (a *App) moveTakesATurn(pane core.ID) bool {
	stillRuns := a.State.MoveMayStillRun(pane)
	for _, p := range append([]core.ID{pane}, a.State.MoveAlong(pane)...) {
		if p == pane && stillRuns {
			continue
		}
		if ag, ok := a.State.AgentForPane(p); ok && ag.InTurn() && a.State.MoveAsks(p) == core.WaitNone {
			return true
		}
	}
	return false
}

func (a *App) moveWaitsForATurn(pane core.ID) bool {
	_, _, p, ok := a.State.Pane(pane)
	if !ok {
		return false
	}
	if p.ContinueNext == nil && p.MoveBegun != nil {
		return p.MoveBegun.Moves && !p.MoveBegun.Now
	}
	if p.ContinueNext == nil || !p.ContinueNext.Moves {
		return false
	}
	if lead := p.ContinueNext.Along; lead != "" {
		if _, _, lp, ok := a.State.Pane(lead); ok && lp.ContinueNext != nil {
			p = lp
		}
	}
	return !p.ContinueNext.Starting && !p.ContinueNext.Now
}

func (a *App) cancelledMove(cmd core.Command) (core.ID, bool) {
	waits := func(pc core.PendingContinue, pane core.ID) (core.ID, bool) {
		if !pc.Moves || pc.Along != "" || pc.Settling || pc.Phase.Left() {
			return "", false
		}
		return cmp.Or(pc.ID, pane), true
	}
	switch c := cmd.(type) {
	case core.CancelContinue:
		_, _, p, ok := a.State.Pane(c.PaneID)
		switch {
		case !ok:
		case p.ContinueNext != nil:
			return waits(*p.ContinueNext, c.PaneID)
		case p.MoveBegun != nil:
			return waits(*p.MoveBegun, c.PaneID)
		}
	case core.CancelWorktreeMove:
		if m, ok := a.State.WorktreeMoveOf(c.WorktreeID); ok && m.Agent != nil && !m.Phase.Left() {
			return waits(m.Agent.Continue, cmp.Or(m.ID, m.Agent.Pane))
		}
	case core.CancelRemEnvStart:
		if _, _, p, ok := a.State.Pane(c.PaneID); ok && p.ContinueNext != nil && p.ContinueNext.Starting {
			return waits(*p.ContinueNext, c.PaneID)
		}
		for _, run := range a.continues {
			if run.pane == c.PaneID && !run.ended && !run.taking {
				return waits(run.pc, run.caller)
			}
		}
	}
	return "", false
}

func (a *App) cutEnded(c core.PendingContinue, pane core.ID, f func(*reportpb.Usage)) {
	key := cmp.Or(c.ID, pane)
	if !c.Moves || c.Along != "" || c.CutCounted || a.cutsCounted[key] {
		return
	}
	if a.cutsCounted == nil {
		a.cutsCounted = map[core.ID]bool{}
	}
	a.cutsCounted[key] = true
	if c.ID != "" {
		_ = a.Dispatch(a.now(), core.MoveCutCounted{Move: c.ID})
	}
	a.Analytics.CountBy(analytics.Bento, f)
}

func (a *App) countMoved(run *continueRun, err error) {
	route := run.route
	if route == nil {
		return
	}
	run.route = nil
	var cs *cancelledStart
	switch {
	case errors.Is(err, errStartCancelled) || errors.As(err, &cs):
	case err != nil:
		a.Analytics.Error(analytics.WithActor(context.Background(), run.actor), analytics.WrapFailure(err, func(u *reportpb.Usage) { u.RemoteEnvironments.AgentMoved.Failed++ }))
	default:
		a.Analytics.Took(a.now().Sub(run.began), route.took)
		a.Analytics.CountBy(run.actor, route.went)
	}
}

var keyHandedOver = map[string]func(*reportpb.Usage){
	remenv.KeyAPIKey:  func(u *reportpb.Usage) { u.RemoteEnvironments.KeyHandedOver.ApiKey++ },
	remenv.KeyGateway: func(u *reportpb.Usage) { u.RemoteEnvironments.KeyHandedOver.Gateway++ },
	remenv.KeyChatGPT: func(u *reportpb.Usage) { u.RemoteEnvironments.KeyHandedOver.ChatgptSignIn++ },
}

var keyTakenBack = map[string]func(*reportpb.Usage){
	remenv.KeyAPIKey:  func(u *reportpb.Usage) { u.RemoteEnvironments.KeyTakenBack.ApiKey++ },
	remenv.KeyGateway: func(u *reportpb.Usage) { u.RemoteEnvironments.KeyTakenBack.Gateway++ },
	remenv.KeyChatGPT: func(u *reportpb.Usage) { u.RemoteEnvironments.KeyTakenBack.ChatgptSignIn++ },
}

func remEnvsOf(hs []core.RemEnv, cores int, memory uint64) (uint32, *reportpb.RemoteEnvironmentClasses) {
	if len(hs) == 0 {
		return 0, nil
	}
	var weaker, alike, stronger uint64
	for _, h := range hs {
		switch remEnvClass(h.Facts.Cores, uint64(max(h.Facts.Memory, 0)), cores, memory) {
		case -1:
			weaker++
		case 1:
			stronger++
		default:
			alike++
		}
	}
	return analytics.RoundedDown(uint64(len(hs))), &reportpb.RemoteEnvironmentClasses{
		Weaker:   analytics.RoundedDown(weaker),
		Alike:    analytics.RoundedDown(alike),
		Stronger: analytics.RoundedDown(stronger),
	}
}

func remEnvClass(remEnvCores int, remEnvMemory uint64, macCores int, macMemory uint64) int {
	if remEnvCores <= 0 || remEnvMemory == 0 || macCores <= 0 || macMemory == 0 {
		return 0
	}
	cores := float64(remEnvCores) / float64(macCores)
	memory := float64(remEnvMemory) / float64(macMemory)
	switch {
	case cores >= 1.25 && memory >= 1.25:
		return 1
	case cores <= 0.75 && memory <= 0.75:
		return -1
	}
	return 0
}
