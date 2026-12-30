package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

const stepOpencode = "OpenCode for Linux"

func (a *App) remEnvStep(paneID core.ID, name, detail string) {
	a.post(func() { a.startStep(a.now(), paneID, name, detail) })
}

func (a *App) remEnvBuildLines(paneID core.ID, log io.Writer, what string) func(remenv.Progress) {
	return func(p remenv.Progress) {
		fmt.Fprintf(log, "  %s\r\n", remenv.Line(p.Text, remenv.MaxDetail))
		if done, total, ok := buildCount(p.Text); ok {
			a.post(func() { a.stepCount(paneID, stepImage, what, done, total) })
		}
	}
}

func (a *App) beginRemEnvStart(now time.Time, paneID core.ID, kind core.AgentKind, sp *core.Space, resume bool) {
	a.clearRemEnvStop(now, paneID)
	a.beginStartWith(now, paneID, resume, false, a.remEnvPlan(paneID, kind, sp, sandbox.KindAgent, resume))
}

func (a *App) clearRemEnvStop(now time.Time, paneID core.ID) {
	if _, _, p, ok := a.State.Pane(paneID); ok && p.Sandbox.Phase == core.PhaseBlocked {
		a.apply(now, core.SetPaneSandbox{PaneID: paneID})
	}
}

func (a *App) remEnvAttachAgain(now time.Time, paneID core.ID, p core.Pane, had string) {
	if had != "" && p.Sandbox.Phase == core.PhaseBlocked {
		a.apply(now, core.SetPaneSandbox{PaneID: paneID})
	}
}

func remEnvStartNames(agentKind core.AgentKind, sp *core.Space, kind string, resume bool) []string {
	var sb core.Sandbox
	var space core.Space
	if sp != nil {
		sb, space = sp.Sandbox, *sp
	}
	sb.Type = core.SandboxDocker
	sb.Image.OwnClaude = false
	ungranted := len(sandbox.Ungranted(sb, space, "", core.SandboxSettings{}, nil)) > 0
	names := startStepNames(sb, kind, agentKind, ungranted)
	if kind != sandbox.KindAgent {
		return names
	}
	return append(names, core.StepContainerStarting, core.StepClaudeStarting, openingName(resume))
}

func (a *App) remEnvPlan(paneID core.ID, agentKind core.AgentKind, sp *core.Space, kind string, resume bool) []core.StartStep {
	names := remEnvStartNames(agentKind, sp, kind, resume)
	paneSpace, wt, _, _ := a.State.Pane(paneID)
	var starts []perf.StartTrace
	if st := a.perfStore(); st != nil {
		starts = startsIn(st.Starts(), string(wt.RemEnv))
	}
	times := typicalSteps(starts, paneSpace.Name, kind, names, a.now())
	remote := "the remote environment"
	if h, ok := a.State.RemEnv(wt.RemEnv); ok && h.Name != "" {
		remote = h.Name
	}
	plan := make([]core.StartStep, 0, len(names))
	for _, n := range names {
		switch n {
		case stepApprovals:
			plan = append(plan, core.StartStep{Name: n, State: core.StepNotHere, Detail: "this Mac's commands; nothing to approve on " + remote})
			continue
		case stepServices:
			plan = append(plan, core.StartStep{Name: n, State: core.StepNotHere, Detail: servicesOnThisMac(sp)})
			continue
		}
		t := times[n]
		if _, tail := tailNames[n]; tail {
			t = a.typicalTail(paneID, n)
		}
		plan = append(plan, core.StartStep{Name: n, Typical: t.usual, Forecast: t.forecast})
	}
	return plan
}

func servicesOnThisMac(sp *core.Space) string {
	var names []string
	if sp != nil {
		for _, s := range sp.Sandbox.Services {
			names = append(names, s.Name)
		}
	}
	if len(names) == 1 {
		return names[0] + " runs on this Mac only"
	}
	return andList(names) + " run on this Mac only"
}

func (a *App) remEnvStartFails(paneID core.ID, create func(ctx context.Context, api remenv.API, screen io.Writer, cols, rows int) (string, error)) func(ctx context.Context, api remenv.API, screen io.Writer, cols, rows int) (string, error) {
	return func(ctx context.Context, api remenv.API, screen io.Writer, cols, rows int) (string, error) {
		id, err := create(ctx, api, screen, cols, rows)
		var cs *cancelledStart
		var ask remEnvScriptAsk
		cancelled := errors.Is(err, errStartCancelled)
		if errors.As(err, new(remEnvHeld)) {
			return id, err
		}
		if errors.Is(err, errStartReplaced) {
			return id, stoppedOnStep{err}
		}
		if err != nil && !errors.Is(err, errGoneThere) && (cancelled || !errors.As(err, &cs) && !errors.As(err, &ask) && ctx.Err() == nil) {
			a.stopSaid(tabClosing(ctx), func() { a.remEnvStartStopped(a.now(), paneID, err) })
			err = stoppedOnStep{err}
		}
		return id, err
	}
}

type tabClosingKey struct{}

func whileTabOpen(ctx context.Context, closing <-chan struct{}) context.Context {
	return context.WithValue(ctx, tabClosingKey{}, closing)
}

func tabClosing(ctx context.Context) <-chan struct{} {
	closing, _ := ctx.Value(tabClosingKey{}).(<-chan struct{})
	return closing
}

func (a *App) stopSaid(gone <-chan struct{}, say func()) {
	said := make(chan struct{})
	a.post(func() {
		defer close(said)
		select {
		case <-gone:
		default:
			say()
		}
	})
	select {
	case <-said:
	case <-gone:
	case <-a.closing.Done():
	}
}

func remEnvStepFailed(sentence string, err error) error {
	return &remenv.Failed{Sentence: remenv.After(sentence, err), Err: err}
}

func (a *App) remEnvStartStopped(now time.Time, paneID core.ID, err error) {
	st, ok := a.startOf(paneID)
	listed := ok && st.Active()
	if !listed {
		_, _, p, in := a.State.Pane(paneID)
		if !in || p.Sandbox.Phase == core.PhaseBlocked {
			return
		}
		first := core.StepServer
		var never containerNeverRan
		if errors.As(err, &never) {
			first = core.StepContainerStarting
		}
		st = core.AgentStart{Began: now, Steps: []core.StartStep{{Name: first, State: core.StepNow, Began: now}}}
	}
	var unreached serverUnreached
	if errors.As(err, &unreached) {
		steps := []core.StartStep{{Name: core.StepServer, State: core.StepNow, Began: st.Began}}
		for _, s := range st.Steps {
			if s.Name == core.StepServer {
				continue
			}
			if s.State == core.StepNow {
				s.State, s.Detail, s.Done, s.Total = core.StepTodo, "", 0, 0
			}
			steps = append(steps, s)
		}
		st.Steps = steps
	}
	var tools remEnvToolsStop
	said := errors.As(err, &tools)
	cancelled := errors.Is(err, errStartCancelled)
	problem := err.Error()
	output := remenv.Line(err.Error(), remenv.MaxDetail)
	var failed *remenv.Failed
	if errors.As(err, &failed) && failed.Said() != "" {
		output = failed.Said()
	}
	if cancelled {
		problem = core.StartCancelledWords
	}
	var on failedOn
	only := errors.As(err, &on) && slices.ContainsFunc(st.Steps, func(s core.StartStep) bool {
		return s.Name == on.step && s.State == core.StepNow
	})
	steps := make([]core.StartStep, 0, len(st.Steps))
	for _, s := range st.Steps {
		if s.Name == core.StepWaiting {
			continue
		}
		switch {
		case s.State == core.StepNow && (cancelled || only && s.Name != on.step):
			s.State, s.Detail, s.Done, s.Total = core.StepTodo, "", 0, 0
		case s.State == core.StepNow:
			s.State, s.Took, s.Output = core.StepFailed, now.Sub(s.Began), output
			if said {
				s.Output = ""
			}
		}
		steps = append(steps, s)
	}
	a.endStart(now, paneID)
	if s, ok := a.sessions.lookup(paneID); ok {
		a.sweepShared(s)
		a.releaseCodex(s)
		a.closeSession(paneID)
	}
	a.closeRemEnvPaneTerm(paneID)
	if _, _, p, in := a.State.Pane(paneID); in && listed && p.RemEnvTerm != "" {
		a.apply(now, core.SetPaneRemEnvTerm{PaneID: paneID})
	}
	a.abandonStart(paneID, problem)
	if ag, ok := a.State.AgentForPane(paneID); ok {
		a.apply(now, core.AgentSetStatus{AgentID: ag.ID, Status: core.Idle})
	}
	older := ""
	var env core.ID
	if _, wt, _, ok := a.State.Pane(paneID); ok && !cancelled {
		older, env = a.serverOlder(wt.RemEnv), wt.RemEnv
	}
	log := stoppedLog(st.Log, err)
	full := env != "" && noSpace(problem+"\n"+log)
	a.apply(now, core.SetPaneSandbox{PaneID: paneID, Sandbox: core.PaneSandbox{
		Type: core.SandboxDocker, Phase: core.PhaseBlocked, Problem: problem,
		Steps: slices.Clip(steps), Log: log, Began: st.Began, ServerOlder: older,
		Unattached: errors.As(err, &unreached) && unreached.attach,
		DiskFull:   full,
	}})
	if full {
		a.remoteDiskFailure(paneID, env)
	}
}

func stoppedLog(log string, err error) string {
	var failed *remenv.Failed
	if !errors.As(err, &failed) {
		return log
	}
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(failed.Output, "\r", "")), "\n")
	last := strings.TrimSpace(lines[len(lines)-1])
	if last == "" || strings.Contains(log, last) {
		return log
	}
	if log != "" && !strings.HasSuffix(log, "\n") {
		log += "\n"
	}
	for _, l := range lines {
		log += "  " + l + "\n"
	}
	if n := len(log); n > core.StartLogMax {
		log = log[n-core.StartLogMax:]
	}
	return log
}

func (a *App) startGateThere(ctx context.Context, paneID core.ID, in core.StartedIn) (asks bool, err error) {
	why := ""
	if err := a.onLoop(ctx, func() {
		if why = a.State.StartRefused(paneID); why == "" {
			if asks = a.asksByNow(paneID, in.StartPlace, in.NoAsking); asks {
				in.NoAsking = false
			}
			a.recordStart(paneID, in.StartPlace, in.NoAsking)
		}
	}); err != nil {
		return false, err
	}
	if why != "" {
		return false, &remenv.Failed{Sentence: why}
	}
	return asks, nil
}

func (a *App) replaceRemEnvSession(paneID core.ID) (replaced bool, before <-chan struct{}) {
	if _, running := a.sessions.lookup(paneID); !running {
		return false, a.startEnds[paneID]
	}
	a.remEnvsState().waits.replace(paneID)
	_, gone := a.closeSession(paneID)
	a.closeRemEnvPaneTerm(paneID)
	earlier := a.startEnds[paneID]
	ended := make(chan struct{})
	a.background(func() {
		defer close(ended)
		gone()
		if earlier != nil {
			<-earlier
		}
	})
	if a.startEnds == nil {
		a.startEnds = map[core.ID]<-chan struct{}{}
	}
	a.startEnds[paneID] = ended
	return true, ended
}

const replacedWaitSaid = 3 * time.Second

func afterReplaced(before <-chan struct{}, remEnv string, create func(ctx context.Context, api remenv.API, screen io.Writer, cols, rows int) (string, error)) func(ctx context.Context, api remenv.API, screen io.Writer, cols, rows int) (string, error) {
	if before == nil {
		return create
	}
	return func(ctx context.Context, api remenv.API, screen io.Writer, cols, rows int) (string, error) {
		said := time.NewTimer(replacedWaitSaid)
		defer said.Stop()
		for waiting := true; waiting; {
			select {
			case <-before:
				waiting = false
			case <-ctx.Done():
				return "", ctx.Err()
			case <-said.C:
				fmt.Fprintf(screen, "Waiting for the start before this one to stop on %s…\r\n", remEnv)
			}
		}
		return create(ctx, api, screen, cols, rows)
	}
}

func (a *App) remEnvCancellable(paneID core.ID, create func(ctx context.Context, api remenv.API, screen io.Writer, cols, rows int) (string, error)) func(ctx context.Context, api remenv.API, screen io.Writer, cols, rows int) (string, error) {
	return func(ctx context.Context, api remenv.API, screen io.Writer, cols, rows int) (string, error) {
		waits := &a.remEnvsState().waits
		sw := waits.open(paneID)
		defer waits.close(paneID, sw)
		ctx, stop := context.WithCancel(ctx)
		defer stop()
		sw.onCancel(stop)
		id, err := create(ctx, api, screen, cols, rows)
		select {
		case <-sw.cancel:
			if id != "" {
				end, cancel := context.WithTimeout(context.Background(), time.Minute)
				_ = api.CloseTerminal(end, id)
				cancel()
			}
			return "", sw.stoppedWith()
		default:
		}
		return id, err
	}
}

type stoppedOnStep struct{ err error }

func (s stoppedOnStep) Error() string { return s.err.Error() }

func (s stoppedOnStep) Unwrap() error { return s.err }

type serverUnreached struct {
	f      *remenv.Failed
	attach bool
}

func (s serverUnreached) Error() string { return s.f.Error() }

func (s serverUnreached) Unwrap() error { return s.f }

func remEnvUnreachedFailed(remEnv, attached string, err error) serverUnreached {
	head := remEnvUnreachedHead(remEnv, attached)
	var ce *remenv.ConnectError
	if errors.As(err, &ce) && said.Why(ce.Output) != "" {
		return serverUnreached{f: remenv.FailedBy(head, "ssh", ce.Output, err), attach: attached != ""}
	}
	return serverUnreached{f: &remenv.Failed{Sentence: head + " " + remenv.Capital(strings.TrimSuffix(said.Of(err), ".")) + ".", Err: err}, attach: attached != ""}
}

func remEnvUnreachedHead(remEnv, attached string) string {
	if attached != "" {
		return fmt.Sprintf("bento couldn't reach its server on %s, so this tab isn't attached to %s there; it may still run.", remEnv, attached)
	}
	return fmt.Sprintf("bento couldn't reach its server on %s, so nothing started there.", remEnv)
}

func (a *App) remEnvStartStops(paneID core.ID, remEnv, program string, attach bool) *remEnvStops {
	attached := ""
	if attach {
		attached = program
	}
	stop := func(gone <-chan struct{}, err error) {
		a.stopSaid(gone, func() { a.remEnvStartStopped(a.now(), paneID, err) })
	}
	return &remEnvStops{
		unreached: func(gone <-chan struct{}, err error) { stop(gone, remEnvUnreachedFailed(remEnv, attached, err)) },
		neverRan: func(gone <-chan struct{}, code int, screen string) {
			sentence := fmt.Sprintf("The container on %s didn't start %s.", remEnv, program)
			stop(gone, containerNeverRan{remenv.FailedBy(sentence, "docker", screen, fmt.Errorf("exit status %d", code))})
		},
	}
}

type containerNeverRan struct{ f *remenv.Failed }

func (c containerNeverRan) Error() string { return c.f.Error() }

func (c containerNeverRan) Unwrap() error { return c.f }

func (a *App) remEnvStartAfresh(ctx context.Context, paneID core.ID, h core.RemEnv, kind core.AgentKind, sp *core.Space, branch string) (*remEnvRun, error) {
	var run *remEnvRun
	held := false
	err := a.onLoop(ctx, func() {
		if held = a.afreshHeld(a.now(), paneID); held {
			return
		}
		a.beginRemEnvStart(a.now(), paneID, kind, sp, true)
		run = a.newRemEnvRun(paneID, h, spaceNameOf(sp), branch, sandbox.KindAgent, true)
	})
	if err != nil {
		return nil, err
	}
	if held {
		return nil, remEnvHeld{}
	}
	return run, nil
}

type remEnvHeld struct{}

func (remEnvHeld) Error() string { return "the start waits before it runs" }

func (a *App) afreshHeld(now time.Time, paneID core.ID) bool {
	sp, _, p, ok := a.State.Pane(paneID)
	if !ok {
		return true
	}
	stops := a.stopsForFile(now, paneID, sp.ID) || a.startHolds(now, sp, p, true, true) || !a.fileGate(now, paneID, sp)
	if stops {
		a.apply(now, core.SetPaneRemEnvTerm{PaneID: paneID})
	}
	return stops
}
