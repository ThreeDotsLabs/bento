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

func (a *App) stepsFor(s *sandboxStart) []core.StartStep {
	var names []string
	if s.sb.Type == core.SandboxVM {
		names = append(names, stepVM)
	}
	if s.sb.Type != core.SandboxMac {
		names = append(names, stepGit)
	}
	if len(sandbox.Ungranted(s.sb, s.sp, "", core.SandboxSettings{})) > 0 {
		names = append(names, stepApprovals)
	}
	services := s.kind == sandbox.KindAgent && len(s.sb.Services) > 0
	if s.sb.Type == core.SandboxMac {
		if services {
			names = append(names, stepServices)
		}
		if len(s.sb.Toolchains) > 0 {
			names = append(names, stepTools)
		}
		names = append(names, stepProfile)
	} else {
		names = append(names, stepImage)
		if len(s.sb.Toolchains) > 0 {
			names = append(names, stepTools)
		}
		if services {
			names = append(names, stepServices)
		}
		if s.kind == sandbox.KindAgent && s.agentKind() == core.AgentCodex {
			names = append(names, stepCodex)
		} else if !s.sb.Image.OwnClaude {
			names = append(names, stepClaude)
		}
		names = append(names, stepVolumes, stepContainer)
	}
	var starts []perf.StartTrace
	if st := a.perfStore(); st != nil {
		starts = st.Starts()
	}
	typical := typicalSteps(starts, s.sp.Name, s.kind, names)
	steps := make([]core.StartStep, len(names))
	for i, n := range names {
		steps[i] = core.StartStep{Name: n, Typical: typical[n]}
	}
	return steps
}

func typicalSteps(starts []perf.StartTrace, space, kind string, names []string) map[string]time.Duration {
	const keep = 5
	took := map[string][]time.Duration{}
	seen := 0
	for _, t := range starts {
		if seen == keep {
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
			took[n] = append(took[n], d)
		}
	}
	out := map[string]time.Duration{}
	for n, ds := range took {
		slices.Sort(ds)
		out[n] = ds[len(ds)/2]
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
	return ctx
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
