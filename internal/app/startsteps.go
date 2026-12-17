package app

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/launchnote"
)

const RunningEvery = time.Second

const maxRunning = 3

type startTrack struct {
	polling bool
	next    time.Time
	actor   analytics.Actor
	restart bool
}

func (a *App) setStart(now time.Time, paneID core.ID, st core.AgentStart) {
	a.apply(now, core.SetAgentStart{PaneID: paneID, Start: st})
	if !st.Active() {
		delete(a.starts, paneID)
		return
	}
	if a.starts == nil {
		a.starts = map[core.ID]*startTrack{}
	}
	if a.starts[paneID] == nil {
		a.starts[paneID] = &startTrack{}
	}
}

func (a *App) startOf(paneID core.ID) (core.AgentStart, bool) {
	_, _, p, ok := a.State.Pane(paneID)
	if !ok || p.Kind != core.PaneAgent {
		return core.AgentStart{}, false
	}
	return p.Starting, true
}

func (a *App) queueStart(now time.Time, paneID core.ID, wake bool) {
	if step, ok := a.keptAttachStep(paneID); ok && !wake {
		a.setStart(now, paneID, core.AgentStart{Began: now, Resume: true, Attach: true,
			Steps: []core.StartStep{{Name: step, State: core.StepNow, Began: now}}})
		a.startAsker(paneID, false)
		return
	}
	steps := []core.StartStep{{Name: core.StepWaiting, State: core.StepNow, Began: now}}
	a.setStart(now, paneID, core.AgentStart{Began: now, Resume: true, Wake: wake, Steps: append(steps, a.tailPlan(paneID, true)...)})
	a.startAsker(paneID, false)
}

func (a *App) tailPlan(paneID core.ID, resume bool) []core.StartStep {
	sp, _, p, ok := a.State.Pane(paneID)
	if !ok {
		return nil
	}
	var names []string
	if sb := a.paneSandbox(sp, p); sb.On() && sb.Type.Containers() && !a.sbx.once[paneID] {
		names = append(names, core.StepContainerStarting)
	}
	names = append(names, core.StepClaudeStarting, openingName(resume))
	out := make([]core.StartStep, 0, len(names))
	for _, n := range names {
		out = append(out, a.tailStep(paneID, n))
	}
	return out
}

func openingName(resume bool) string {
	if resume {
		return core.StepOpening
	}
	return core.StepFirstScreen
}

func (a *App) noteQueue(now time.Time) {
	free := a.placesFree(now)
	for i, id := range a.boot.queue {
		st, ok := a.startOf(id)
		if !ok || !st.Waiting() {
			continue
		}
		detail := "next · " + a.queueWords(now)
		if i > 0 {
			detail = fmt.Sprintf("%d ahead of this one · ", i) + a.queueWords(now)
		}
		held := st.Held || i >= free
		if st.Steps[0].Detail == detail && st.Held == held {
			continue
		}
		st.Steps = slices.Clone(st.Steps)
		st.Steps[0].Detail = detail
		st.Held = held
		a.setStart(now, id, st)
	}
}

func (a *App) queueWords(now time.Time) string {
	n := startsAtOnce(a.memoryPressure(now))
	at := fmt.Sprintf("%d start at once", n)
	if n < AgentStartsAtOnce {
		at += " while the Mac is short of memory"
	}
	return at
}

func (a *App) beginStart(now time.Time, paneID core.ID, resume bool) {
	a.beginStartWith(now, paneID, resume, a.tailPlan(paneID, resume))
}

func (a *App) beginAttach(now time.Time, paneID core.ID, step string) {
	if st, ok := a.startOf(paneID); ok && st.Attach {
		if cur, ok := st.Now(); ok && cur.Name == step {
			return
		}
	}
	a.beginStartWith(now, paneID, true, []core.StartStep{{Name: step}})
	if st, ok := a.startOf(paneID); ok {
		st.Attach = true
		a.setStart(now, paneID, st)
	}
	a.startStep(now, paneID, step, "")
}

func (a *App) keptAttachStep(paneID core.ID) (string, bool) {
	_, wt, p, ok := a.State.Pane(paneID)
	if !ok || p.Kind != core.PaneAgent {
		return "", false
	}
	if _, live := a.sessions.lookup(paneID); live {
		return "", false
	}
	if a.State.WorktreePlace(wt).ServerKeepsItsPrograms() {
		ag, _ := a.State.AgentForPane(paneID)
		if p.RemEnvTerm == "" || p.JoinedFrom != "" || ag.Asleep {
			return "", false
		}
		return core.StepAttachingServer, true
	}
	if p.HelperTerm == "" || a.Helper == nil {
		return "", false
	}
	return core.StepAttaching, true
}

func (a *App) beginStartWith(now time.Time, paneID core.ID, resume bool, plan []core.StartStep) {
	st, ok := a.startOf(paneID)
	if !ok {
		return
	}
	if a.paneStartError(paneID) != "" {
		a.apply(now, core.SetPaneStart{PaneID: paneID, At: now})
	}
	goesOn := st.Active()
	switch {
	case st.Waiting() && st.Held:
		st.Steps = []core.StartStep{st.Steps[0]}
		st.Steps[0].State, st.Steps[0].Took = core.StepDone, now.Sub(st.Steps[0].Began)
	case st.Waiting():
		st.Steps = nil
	default:
		st = core.AgentStart{Began: now}
	}
	st.Steps = append(st.Steps, plan...)
	st.Resume, st.Running = resume, nil
	a.setStart(now, paneID, st)
	a.startAsker(paneID, goesOn)
}

func (a *App) startStep(now time.Time, paneID core.ID, name, detail string) {
	st, ok := a.startOf(paneID)
	if !ok || !st.Active() {
		return
	}
	st.Steps = slices.Clone(st.Steps)
	for i := range st.Steps {
		if st.Steps[i].State == core.StepNow {
			st.Steps[i].State, st.Steps[i].Took = core.StepDone, now.Sub(st.Steps[i].Began)
		}
	}
	planned := false
	for i := range st.Steps {
		if st.Steps[i].Name == name && st.Steps[i].State == core.StepTodo {
			st.Steps[i].State, st.Steps[i].Began, st.Steps[i].Detail = core.StepNow, now, detail
			planned = true
			break
		}
	}
	if !planned {
		step := a.tailStep(paneID, name)
		step.State, step.Began, step.Detail = core.StepNow, now, detail
		st.Steps = append(st.Steps, step)
	}
	st.Running = nil
	a.setStart(now, paneID, st)
	if t := a.starts[paneID]; t != nil {
		t.next = now
	}
}

func (a *App) setTailWait(now time.Time, paneID core.ID, w core.StepWait) {
	st, ok := a.startOf(paneID)
	if !ok || !st.Active() {
		return
	}
	st.Steps = slices.Clone(st.Steps)
	for i := range st.Steps {
		if st.Steps[i].Name == core.StepContainerStarting && st.Steps[i].State == core.StepNow {
			if !w.Ended.IsZero() {
				if len(st.Steps[i].Waits) == 0 {
					return
				}
				ended := st.Steps[i].Waits[0]
				ended.Ended = w.Ended
				w = ended
			}
			st.Steps[i].Waits = []core.StepWait{w}
			a.setStart(now, paneID, st)
			return
		}
	}
}

func (a *App) stepAfter(now time.Time, paneID core.ID, from, next, detail string) {
	st, ok := a.startOf(paneID)
	if !ok {
		return
	}
	if cur, ok := st.Now(); ok && cur.Name == from {
		a.startStep(now, paneID, next, detail)
	}
}

func (a *App) claudeStarting(now time.Time, paneID core.ID, resume bool, sessionID string) {
	st, ok := a.startOf(paneID)
	if !ok || !st.Active() {
		return
	}
	if st.Resume != resume {
		st.Resume = resume
		st.Steps = slices.Clone(st.Steps)
		for i := range st.Steps {
			if st.Steps[i].Name == openingName(!resume) && st.Steps[i].State == core.StepTodo {
				st.Steps[i] = a.tailStep(paneID, openingName(resume))
			}
		}
		a.setStart(now, paneID, st)
	}
	a.startStep(now, paneID, core.StepClaudeStarting, claudeDetail(resume, sessionID))
}

func claudeDetail(resume bool, sessionID string) string {
	if resume && sessionID != "" {
		return "conversation " + shortID(sessionID)
	}
	return ""
}

func shortID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

func (a *App) startHooked(now time.Time, paneID core.ID) {
	st, ok := a.startOf(paneID)
	if !ok {
		return
	}
	a.stepAfter(now, paneID, core.StepClaudeStarting, openingName(st.Resume), "")
}

func (a *App) endStart(now time.Time, paneID core.ID) {
	if st, ok := a.startOf(paneID); ok && st.Active() {
		a.setStart(now, paneID, core.AgentStart{})
	}
	delete(a.starts, paneID)
}

func (a *App) tickStarts(now time.Time) {
	for id, t := range a.starts {
		_, _, p, ok := a.State.Pane(id)
		if !ok || p.Kind != core.PaneAgent || !p.Starting.Active() {
			delete(a.starts, id)
			continue
		}
		if p.StartError != "" || p.Sandbox.Phase == core.PhaseBlocked {
			a.endStart(now, id)
			continue
		}
		s := a.sessions.get(id)
		if s != nil {
			a.readLauncher(now, id, s)
		}
		if s != nil && s.shown() && !launchnote.Holds(s.launcherNotes()) && !a.startSaidByBento(s) {
			a.launcherUp(id)
			a.agentUp(now, p)
			a.endStart(now, id)
			a.startDrawn(id)
			a.forgetScreen(id)
			if ag, ok := a.State.AgentForPane(id); ok && !ag.WakeDraft.Empty() {
				a.deliverOutbox(now, ag.ID)
			}
			continue
		}
		if s != nil && s.exited {
			a.endStart(now, id)
			continue
		}
		if due, ok := keptScreenDue(p.Starting); ok && !now.Before(due) {
			a.keptScreenPastItsLimit(id)
			continue
		}
		cur, ok := p.Starting.Now()
		if !ok || s == nil || t.polling || now.Before(t.next) {
			continue
		}
		switch cur.Name {
		case core.StepClaudeStarting, core.StepOpening, core.StepFirstScreen:
			a.readRunning(now, id, s, t)
		}
	}
}

func (a *App) startsWake() (time.Time, bool) {
	var at time.Time
	for id, t := range a.starts {
		if !t.polling && (at.IsZero() || t.next.Before(at)) {
			at = t.next
		}
		if _, _, p, ok := a.State.Pane(id); ok {
			if due, ok := keptScreenDue(p.Starting); ok && (at.IsZero() || due.Before(at)) {
				at = due
			}
		}
	}
	return at, !at.IsZero()
}

type rawProc struct {
	pid, parent int
	argv        []string
	started     time.Time
}

func (a *App) readRunning(now time.Time, id core.ID, s *session, t *startTrack) {
	var list func() ([]rawProc, error)
	if c, ok := a.sbx.containers[id]; ok {
		lister, ok := sandbox.ListerOf(c.engine)
		if !ok {
			return
		}
		cid := c.id
		list = func() ([]rawProc, error) {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			procs, err := lister.Running(ctx, cid)
			out := make([]rawProc, 0, len(procs))
			for _, p := range procs {
				out = append(out, rawProc{pid: p.Pid, parent: p.Parent, argv: strings.Fields(p.Args), started: p.Started})
			}
			return out, err
		}
	} else if run := s.run; run != nil {
		list = func() ([]rawProc, error) {
			procs, err := run.Processes(context.Background())
			out := make([]rawProc, 0, len(procs))
			for _, p := range procs {
				out = append(out, rawProc{pid: p.Pid, parent: p.Parent, argv: p.Argv, started: p.Started})
			}
			return out, err
		}
	} else {
		term := s.term
		list = func() ([]rawProc, error) {
			procs := term.Running()
			out := make([]rawProc, 0, len(procs))
			for _, p := range procs {
				out = append(out, rawProc{pid: p.Pid, parent: p.Parent, argv: p.Argv, started: p.Started})
			}
			return out, nil
		}
	}
	t.polling, t.next = true, now.Add(RunningEvery)
	a.background(func() {
		procs, err := list()
		a.post(func() {
			if cur := a.starts[id]; cur == t {
				t.polling = false
			}
			if err != nil {
				return
			}
			a.setRunning(a.now(), id, nowRunning(procs))
		})
	})
}

func (a *App) setRunning(now time.Time, id core.ID, lines []core.RunningLine) {
	st, ok := a.startOf(id)
	if !ok || !st.Active() {
		return
	}
	cur, ok := st.Now()
	if !ok || (cur.Name != core.StepClaudeStarting && cur.Name != core.StepOpening && cur.Name != core.StepFirstScreen) {
		return
	}
	for i := range lines {
		for _, old := range st.Running {
			if old.Command == lines[i].Command && absDuration(old.Since.Sub(lines[i].Since)) < 2*time.Second {
				lines[i].Since = old.Since
			}
		}
	}
	if slices.Equal(lines, st.Running) {
		return
	}
	st.Running = lines
	a.setStart(now, id, st)
}

func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

var quietProcs = []string{"dbus-daemon", "docker-init", "tini"}

func nowRunning(procs []rawProc) []core.RunningLine {
	parents := map[int]bool{}
	for _, p := range procs {
		parents[p.parent] = true
	}
	var leaves []rawProc
	for _, p := range procs {
		if parents[p.pid] || len(p.argv) == 0 || slices.Contains(quietProcs, path.Base(p.argv[0])) {
			continue
		}
		leaves = append(leaves, p)
	}
	slices.SortStableFunc(leaves, func(x, y rawProc) int { return x.started.Compare(y.started) })
	out := make([]core.RunningLine, 0, maxRunning)
	for _, p := range leaves {
		if len(out) == maxRunning {
			break
		}
		out = append(out, core.RunningLine{Command: tidyCommand(p.argv), Since: p.started})
	}
	return out
}

const maxCommand = 160

func tidyCommand(argv []string) string {
	var out []string
	for i := 0; i < len(argv); i++ {
		arg := argv[i]
		if i == 0 {
			out = append(out, path.Base(arg))
			continue
		}
		if arg == "-c" && i+1 < len(argv) && strings.Contains(argv[i+1], "=") {
			i++
			continue
		}
		if strings.HasPrefix(arg, "{") || strings.HasPrefix(arg, "[") {
			if n := len(out); n > 1 && strings.HasPrefix(out[n-1], "--") {
				out = out[:n-1]
			}
			continue
		}
		out = append(out, arg)
	}
	s := strings.Join(out, " ")
	if len(s) > maxCommand {
		s = s[:maxCommand] + "…"
	}
	return s
}

func (a *App) typicalTail(paneID core.ID, name string) stepTime {
	sp, wt, _, ok := a.State.Pane(paneID)
	if !ok || name == core.StepWaiting {
		return stepTime{}
	}
	var starts []perf.StartTrace
	if st := a.perfStore(); st != nil {
		starts = startsIn(st.Starts(), string(wt.RemEnv))
	}
	return typicalTail(starts, sp.Name, sandbox.KindAgent, a.now())[name]
}

func (a *App) tailStep(paneID core.ID, name string) core.StartStep {
	t := a.typicalTail(paneID, name)
	return core.StartStep{Name: name, Typical: t.usual, Forecast: t.forecast}
}

var tailNames = map[string]string{
	"Container starting":             core.StepContainerStarting,
	"Boot and firewall":              core.StepContainerStarting,
	"Setup and Claude Code starting": core.StepClaudeStarting,
	"Claude Code starting":           core.StepClaudeStarting,
	core.StepOpening:                 core.StepOpening,
	core.StepFirstScreen:             core.StepFirstScreen,
}

func typicalTail(starts []perf.StartTrace, space, kind string, now time.Time) map[string]stepTime {
	took := map[string][]stepRun{}
	for _, t := range starts {
		if t.Space != space || t.Kind != kind || t.End.IsZero() || t.Err != "" {
			continue
		}
		sums := map[string]time.Duration{}
		for _, st := range t.Steps {
			name, ok := tailNames[st.Name]
			if st.Parent != -1 || st.End.IsZero() || !ok {
				continue
			}
			sums[name] += st.End.Sub(st.Start)
		}
		for n, d := range sums {
			if len(took[n]) < waitsKept {
				took[n] = append(took[n], stepRun{took: d, end: t.End})
			}
		}
	}
	out := map[string]stepTime{}
	for n, runs := range took {
		out[n] = timesOf(runs, now)
	}
	return out
}

const resumeRetry = 30 * time.Second

func (a *App) tickResumes(now time.Time) {
	for _, ag := range a.State.Agents {
		if ag.Status != core.Interrupted || !ag.Resuming || ag.Asleep {
			continue
		}
		_, _, p, ok := a.State.Pane(ag.PaneID)
		if !ok || p.Kind != core.PaneAgent || p.StartError != "" || p.Starting.Active() || p.HeldCommand != "" {
			continue
		}
		switch p.Sandbox.Phase {
		case core.PhaseBlocked, core.PhaseNeedsGrant, core.PhasePreparing, core.PhaseBuilding:
			continue
		}
		if _, live := a.sessions.lookup(p.ID); live || slices.Contains(a.boot.queue, p.ID) {
			continue
		}
		if at, ok := a.resumesAsked[p.ID]; ok && now.Sub(at) < resumeRetry {
			continue
		}
		if a.resumesAsked == nil {
			a.resumesAsked = map[core.ID]time.Time{}
		}
		a.resumesAsked[p.ID] = now
		a.startAgent(now, p.ID, true)
	}
}
