package app

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

const (
	stepApprovals = "Approvals"
	stepImage     = "Image"
	stepTools     = "Tools"
	stepServices  = "Services"
	stepClaude    = "Claude Code for Linux"
	stepCodex     = "Codex for Linux"
	stepVolumes   = "Volumes"
	stepContainer = "Container"
	stepProfile   = "Profile"
	stepVM        = "The VM"
	stepGit       = "Git"
)

const (
	stepMacFacts       = "Mac facts"
	stepGitIdentity    = "Git identity"
	stepMCPPlan        = "MCP plan"
	stepAgentHome      = "Agent home"
	stepSandboxFolders = "Sandbox folders"
	stepCacheFacts     = "Caches"
	stepPlantedLinks   = "Planted links"
)

func (s *sandboxStart) linuxProgram() string {
	return linuxProgramStep(s.sb, s.kind, s.agentKind())
}

func linuxProgramStep(sb core.Sandbox, kind string, agentKind core.AgentKind) string {
	if kind == sandbox.KindAgent {
		switch k := agentKind; {
		case k == core.AgentCodex:
			return stepCodex
		case k == core.AgentOpencode:
			return stepOpencode
		case !sandbox.ClaudeAgent(k):
			return ""
		}
	}
	if sb.Image.OwnClaude {
		return ""
	}
	return stepClaude
}

func (a *App) stepsFor(s *sandboxStart) []core.StartStep {
	ungranted := len(sandbox.Ungranted(s.sb, s.sp, "", core.SandboxSettings{}, nil)) > 0
	names := startStepNames(s.sb, s.kind, s.agentKind(), ungranted)
	var starts []perf.StartTrace
	if st := a.perfStore(); st != nil {
		starts = st.Starts()
	}
	times := typicalSteps(startsIn(starts, ""), s.sp.Name, s.kind, names, a.now())
	steps := make([]core.StartStep, len(names))
	for i, n := range names {
		steps[i] = core.StartStep{Name: n, Typical: times[n].usual, Forecast: times[n].forecast}
	}
	return steps
}

func startStepNames(sb core.Sandbox, kind string, agentKind core.AgentKind, ungranted bool) []string {
	var names []string
	if sb.Type == core.SandboxVM {
		names = append(names, stepVM)
	}
	if sb.Type != core.SandboxMac {
		names = append(names, stepGit)
	}
	if ungranted {
		names = append(names, stepApprovals)
	}
	services := kind == sandbox.KindAgent && len(sb.Services) > 0
	if sb.Type == core.SandboxMac {
		if services {
			names = append(names, stepServices)
		}
		if len(sb.Toolchains) > 0 {
			names = append(names, stepTools)
		}
		return append(names, stepProfile)
	}
	names = append(names, stepImage)
	if len(sb.Toolchains) > 0 {
		names = append(names, stepTools)
	}
	if services {
		names = append(names, stepServices)
	}
	if step := linuxProgramStep(sb, kind, agentKind); step != "" {
		names = append(names, step)
	}
	return append(names, stepVolumes, stepContainer)
}

type stepTime struct{ usual, forecast time.Duration }

type stepRun struct {
	took time.Duration
	end  time.Time
}

func timesOf(runs []stepRun, now time.Time) stepTime {
	runs = runs[:min(len(runs), waitsKept)]
	took := func(rs []stepRun) []time.Duration {
		out := make([]time.Duration, len(rs))
		for i, r := range rs {
			out[i] = r.took
		}
		return out
	}
	t := stepTime{usual: middle(took(runs))}
	t.forecast = t.usual
	if len(runs) >= perf.ForecastRuns {
		recent := runs[:perf.ForecastRuns]
		if !slices.ContainsFunc(recent, func(r stepRun) bool { return now.Sub(r.end) > perf.ForecastWithin }) {
			t.forecast = middle(took(recent))
		}
	}
	return t
}

func typicalSteps(starts []perf.StartTrace, space, kind string, names []string, now time.Time) map[string]stepTime {
	took := map[string][]stepRun{}
	seen := 0
	for _, t := range starts {
		if seen == waitsKept {
			break
		}
		if t.Space != space || t.Kind != kind || t.End.IsZero() || t.Err != "" {
			continue
		}
		seen++
		sums := map[string]time.Duration{}
		cur := ""
		for _, st := range t.Steps {
			if st.Parent != -1 || st.End.IsZero() {
				continue
			}
			if st.Name == "Container starting" {
				break
			}
			if slices.Contains(names, st.Name) {
				cur = st.Name
			}
			if cur != "" {
				sums[cur] += st.End.Sub(st.Start)
			}
		}
		for n, d := range sums {
			took[n] = append(took[n], stepRun{took: d, end: t.End})
		}
	}
	out := map[string]stepTime{}
	for n, runs := range took {
		out[n] = timesOf(runs, now)
	}
	return out
}

func enterStep(p *core.PaneSandbox, name string, now time.Time) {
	endStep(p, now, core.StepDone)
	for i := range p.Steps {
		if p.Steps[i].Name == name {
			p.Steps[i].State, p.Steps[i].Began = core.StepNow, now
			return
		}
	}
	p.Steps = append(p.Steps, core.StartStep{Name: name, State: core.StepNow, Began: now})
}

func endStep(p *core.PaneSandbox, now time.Time, state core.StepState) {
	for i := range p.Steps {
		if p.Steps[i].State == core.StepNow {
			p.Steps[i].State, p.Steps[i].Took = state, now.Sub(p.Steps[i].Began)
		}
	}
}

func finishSteps(steps []core.StartStep, now time.Time) []core.StartStep {
	out := slices.Clone(steps)
	for i := range out {
		switch out[i].State {
		case core.StepNow:
			out[i].State, out[i].Took = core.StepDone, now.Sub(out[i].Began)
		case core.StepTodo:
			out[i].State = core.StepDone
		}
	}
	return out
}

var buildStep = regexp.MustCompile(`^(?:\[\s*(\d+)/(\d+)\]|Step (\d+)/(\d+) :)\s*(.*)$`)

func buildLine(p *core.PaneSandbox, line string) {
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}
	for i := range p.Steps {
		st := &p.Steps[i]
		if st.State != core.StepNow {
			continue
		}
		if m := buildStep.FindStringSubmatch(line); m != nil {
			done, total := m[1], m[2]
			if done == "" {
				done, total = m[3], m[4]
			}
			st.Done, _ = strconv.Atoi(done)
			st.Total, _ = strconv.Atoi(total)
			st.Output = m[5]
			return
		}
		st.Output = line
		return
	}
}

func showProgress(p *core.PaneSandbox, before, now string) {
	if now == "" || now == before {
		return
	}
	for i := range p.Steps {
		if p.Steps[i].State == core.StepNow {
			p.Steps[i].Output = now
		}
	}
}

func hasStep(steps []core.StartStep, name string) bool {
	return slices.ContainsFunc(steps, func(s core.StartStep) bool { return s.Name == name })
}

func grantItems(ls []sandbox.Loosening) []core.GrantItem {
	out := make([]core.GrantItem, 0, len(ls))
	for _, l := range ls {
		out = append(out, core.GrantItem{Kind: l.Grant, Value: l.Value, Line: l.Line})
	}
	return out
}

func (a *App) startContext(pane core.ID) context.Context {
	if a.sbx.cancels == nil {
		a.sbx.cancels = map[core.ID]context.CancelFunc{}
	}
	if c := a.sbx.cancels[pane]; c != nil {
		c()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.sbx.cancels[pane] = cancel
	ctx = withFlightTag(ctx, string(pane))
	return perf.WithCallBy(ctx, perf.CallBy{Start: true})
}

func (a *App) retryShared(now time.Time, pane core.ID) {
	for _, other := range a.sbx.flight.abandon(string(pane)) {
		a.apply(now, core.RestartPane{PaneID: core.ID(other)})
	}
}

func (a *App) endStartContext(pane core.ID) {
	if c := a.sbx.cancels[pane]; c != nil {
		c()
		delete(a.sbx.cancels, pane)
	}
}

func (a *App) cancelStart(now time.Time, pane core.ID) {
	if a.sbx.gen == nil {
		a.sbx.gen = map[core.ID]int{}
	}
	a.sbx.gen[pane]++
	a.endStartContext(pane)
	a.endSignInWait(pane)
	if run := a.RemEnvs.run; run != nil {
		run.waits.cancel(pane)
	}
	delete(a.sbx.starting, pane)
	a.abandonStart(pane, "cancelled")
	a.giveBackTask(pane, "start it again: its start was cancelled")
	if _, _, p, ok := a.State.Pane(pane); ok {
		ps := p.Sandbox
		ps.Steps = slices.Clone(ps.Steps)
		endStep(&ps, now, core.StepFailed)
		a.apply(now, core.SetPaneSandbox{PaneID: pane, Sandbox: ps})
	}
}

func stepDetail(p *core.PaneSandbox, name, detail string) {
	for i := range p.Steps {
		if p.Steps[i].Name == name {
			p.Steps[i].Detail = detail
		}
	}
}
