package app

import (
	"slices"
	"strconv"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/perf"
)

func (a *App) withUsualSteps(cmd core.Command) core.Command {
	switch c := cmd.(type) {
	case core.AddNotice:
		c.Notice = a.usualSteps(c.Notice, nil)
		return c
	case core.UpdateNotice:
		var old *core.Notice
		for i := range a.State.Notices {
			if a.State.Notices[i].ID == c.Notice.ID {
				old = &a.State.Notices[i]
			}
		}
		c.Notice = a.usualSteps(c.Notice, old)
		return c
	case core.SetCommitRun:
		if c.Run == nil {
			return c
		}
		var old *core.Notice
		if _, wt, ok := a.worktreeOf(c.WorktreeID); ok && wt.Changes.Run != nil {
			old = &core.Notice{Kind: "commit", Progress: wt.Changes.Run}
		}
		n := a.usualSteps(core.Notice{Kind: "commit", WorktreeID: c.WorktreeID, Progress: c.Run}, old)
		c.Run = n.Progress
		return c
	}
	return cmd
}

func (a *App) usualSteps(n core.Notice, old *core.Notice) core.Notice {
	if n.Progress == nil || len(n.Progress.Steps) == 0 || n.Kind == "" {
		return n
	}
	usual := a.usual()
	if usual == nil {
		return n
	}
	p := *n.Progress
	p.Steps = append([]core.ProgressStep(nil), p.Steps...)
	place := a.stepPlace(n)
	for i := range p.Steps {
		st := &p.Steps[i]
		op := stepOp(n.Kind, *st, i)
		if st.Kind != "" && slices.ContainsFunc(p.Steps, func(o core.ProgressStep) bool { return o.Kind == st.Kind && o != *st }) {
			op += "/" + strconv.Itoa(i)
		}
		if st.Typical == 0 && st.State != core.StepDone && st.State != core.StepFailed {
			st.Typical = usual.Typical(place, op)
			st.Forecast = usual.Forecast(place, op, a.now())
		}
		if st.State == core.StepDone && !st.Start.IsZero() && !st.End.IsZero() && !stepWasDone(old, *st, i) {
			usual.Add(place, op, st.End.Sub(st.Start), st.End)
		}
	}
	n.Progress = &p
	return n
}

func stepOp(kind string, st core.ProgressStep, i int) string {
	if st.Kind != "" {
		return "step/" + kind + "/" + st.Kind
	}
	return "step/" + kind + "/" + strconv.Itoa(i)
}

func stepWasDone(old *core.Notice, st core.ProgressStep, i int) bool {
	if old == nil || old.Progress == nil || i >= len(old.Progress.Steps) {
		return false
	}
	o := old.Progress.Steps[i]
	return o.State == core.StepDone && o.Kind == st.Kind && o.Start.Equal(st.Start)
}

func (a *App) stepPlace(n core.Notice) string {
	if n.WorktreeID != "" {
		if _, wt, ok := a.worktreeOf(n.WorktreeID); ok && wt.RemEnv != "" {
			return string(wt.RemEnv)
		}
	}
	return perf.ThisMac
}
