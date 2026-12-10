package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/isolation"
	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/probe"
)

type macVerifyRun struct {
	run  isolation.Run
	gen  int
	stop context.CancelFunc
}

func (a *App) SandboxVerifyRun(spaceID core.ID) isolation.Run {
	return a.sbx.verifyRuns[spaceID].run
}

func (a *App) StopVerifySandbox(spaceID core.ID) {
	vr, ok := a.sbx.verifyRuns[spaceID]
	if !ok || vr.run.State != isolation.Running {
		return
	}
	vr.stop()
	vr.run.State, vr.run.At, vr.run.Preparing = isolation.Stopped, a.now(), ""
	a.sbx.verifyRuns[spaceID] = vr
	a.sbx.verify[spaceID] = VerifyState{At: a.now(), Problem: "stopped before its end"}
}

func (a *App) startMacVerifyRun(sp core.Space, wt core.Worktree, sb core.Sandbox, limit time.Duration) (ctx context.Context, on func(probe.Attempt), end func(probe.Result, error)) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	if a.sbx.verifyRuns == nil {
		a.sbx.verifyRuns = map[core.ID]macVerifyRun{}
	}
	a.sbx.verifyGen++
	gen, id := a.sbx.verifyGen, sp.ID
	run := isolation.Run{State: isolation.Running, Of: sp.Name, Space: sp.Name, Key: sandbox.Key(sp.Sandbox), Checks: isolation.MacChecks()}
	what := "Docker is starting a container as an agent's of " + sp.Name + " / " + wt.DisplayName() + " is"
	if sb.Type == core.SandboxMac {
		what = "bento is starting its own program under the profile of " + sp.Name + "'s agents"
	}
	run.PrepareStep(verifySandbox, what, a.now())
	run.Usually = a.usual().Typical(perf.ThisMac, usualVerify(verifySandbox))
	run.Forecast = a.usual().Forecast(perf.ThisMac, usualVerify(verifySandbox), a.now())
	a.sbx.verifyRuns[id] = macVerifyRun{run: run, gen: gen, stop: cancel}
	mine := func() (macVerifyRun, bool) {
		vr, ok := a.sbx.verifyRuns[id]
		return vr, ok && vr.gen == gen && vr.run.State == isolation.Running
	}
	got := func(r *isolation.Run, at probe.Attempt, now time.Time) {
		if r.Preparing != "" || r.From.IsZero() {
			if r.Step == verifySandbox {
				a.usual().Add(perf.ThisMac, usualVerify(verifySandbox), now.Sub(r.Since), now)
			}
			r.Began(now)
		}
		o, why := isolation.MacOutcome(sandbox.JudgeOne(at, sb, sp.Name))
		r.Got(at.Name, probe.Labels[at.Name], o, why, "", now)
	}
	on = func(at probe.Attempt) {
		if at.Name == probe.WriteOutside {
			return
		}
		a.post(func() {
			if vr, ok := mine(); ok {
				got(&vr.run, at, a.now())
				a.sbx.verifyRuns[id] = vr
			}
		})
	}
	end = func(res probe.Result, err error) {
		cancel()
		vr, ok := mine()
		if !ok {
			return
		}
		now := a.now()
		vr.run.At, vr.run.Preparing = now, ""
		st := VerifyState{Result: res, At: now}
		if err != nil {
			st.Problem = err.Error()
			vr.run.State, vr.run.Err = isolation.Failed, sentence(err.Error())
			vr.run.Output = errOutput(err)
			var vf verifyFailed
			if errors.As(err, &vf) {
				vr.run.Err, vr.run.Said, vr.run.Quiet, vr.run.Output = sentence(vf.text), vf.said, vf.quiet, vf.out
				if vf.said != "" {
					vr.run.By = "It"
				}
			}
		} else {
			for _, at := range res.Attempts {
				if c, ok := checkOf(vr.run, at.Name); !ok || c.Outcome == isolation.Pending {
					got(&vr.run, at, now)
				}
			}
			vr.run.State = isolation.Done
			if strings.Contains(res.Sentence, "doesn't stop a deliberate attack") {
				vr.run.Note = "With your Docker's socket inside, anything in this sandbox can start a container that mounts your whole disk."
			}
		}
		a.sbx.verify[id], a.sbx.verifyRuns[id] = st, vr
	}
	return ctx, on, end
}

func checkOf(r isolation.Run, id string) (isolation.Check, bool) {
	for _, c := range r.Checks {
		if c.ID == id {
			return c, true
		}
	}
	return isolation.Check{}, false
}

func sentence(s string) string {
	if s == "" {
		return "The checks ended without saying why."
	}
	return sentenceCap(s)
}

func followAttempts(ctx context.Context, eng sandbox.Engine, id string, feed *probe.Feed, done <-chan struct{}) {
	t := time.NewTicker(120 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-done:
			return
		case <-ctx.Done():
			return
		case <-t.C:
			if out, err := eng.Logs(ctx, id); err == nil {
				feed.Read(out)
			}
		}
	}
}
