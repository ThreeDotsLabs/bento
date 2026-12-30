package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/isolation"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/image"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/probe"
)

type remEnvVerifyRun struct {
	run  isolation.Run
	gen  int
	stop context.CancelFunc
}

func (a *App) RemEnvIsolationRun(id core.ID) (isolation.Run, bool) {
	vr, ok := a.remEnvsState().verifyRuns[id]
	return vr.run, ok
}

func (a *App) StopRemEnvIsolation(id core.ID) {
	st := a.remEnvsState()
	vr, ok := st.verifyRuns[id]
	if !ok || vr.run.State != isolation.Running {
		return
	}
	vr.stop()
	vr.run.State, vr.run.At, vr.run.Preparing = isolation.Stopped, a.now(), ""
	st.verifyRuns[id] = vr
	v := st.verified[id]
	v.Running, v.At, v.Err = false, a.now(), "stopped before its end"
	st.verified[id] = v
}

func (a *App) setRemEnvVerifyRun(id core.ID, run isolation.Run) {
	st := a.remEnvsState()
	if st.verifyRuns == nil {
		st.verifyRuns = map[core.ID]remEnvVerifyRun{}
	}
	st.verifyRuns[id] = remEnvVerifyRun{run: run}
}

func (a *App) runRemEnvVerify(h core.RemEnv, spec remenv.AgentSpec, pkgs []string, of, space string, asked core.ID, sb core.Sandbox) {
	id := h.ID
	st := a.remEnvsState()
	live := h.Revision >= remenvapi.VerifyStreamSince
	run := isolation.Run{State: isolation.Running, Of: of, On: h.Name, Space: space, AtEnd: !live, ServerRevision: h.Revision}
	if sp, ok := a.State.SpaceByName(space); ok && space != "" {
		run.Key = sandbox.Key(sp.Sandbox)
	}
	run.PrepareStep("reach", "ssh is reaching bento's server on "+h.Name, a.now())
	run.Usually = a.usual().Typical(string(id), usualVerify("reach"))
	run.Forecast = a.usual().Forecast(string(id), usualVerify("reach"), a.now())
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	st.verifyGen++
	gen := st.verifyGen
	if st.verifyRuns == nil {
		st.verifyRuns = map[core.ID]remEnvVerifyRun{}
	}
	st.verifyRuns[id] = remEnvVerifyRun{run: run, gen: gen, stop: cancel}
	change := func(f func(r *isolation.Run)) {
		a.post(func() {
			vr, ok := a.remEnvsState().verifyRuns[id]
			if !ok || vr.gen != gen || vr.run.State != isolation.Running {
				return
			}
			was, began := vr.run.Step, vr.run.StepBegan()
			f(&vr.run)
			if vr.run.Step != was || vr.run.StepBegan() != began {
				a.verifyStepTook(id, was, began)
				if vr.run.Step != "" {
					vr.run.Usually = a.usual().Typical(string(id), usualVerify(vr.run.Step))
					vr.run.Forecast = a.usual().Forecast(string(id), usualVerify(vr.run.Step), a.now())
				}
			}
			a.remEnvsState().verifyRuns[id] = vr
		})
	}
	var answered atomic.Uint64
	a.background(func() {
		defer cancel()
		var checks []remenv.IsolationCheck
		err := func() error {
			api, release, err := a.remEnvAPIAsked(h)
			if err != nil {
				return err
			}
			defer release()
			fresh, freshDone, err := a.remEnvServerFirst(ctx, h, api, serverFirstSay{
				before: "before Verify",
				updating: func(to uint64, _ string) {
					change(func(r *isolation.Run) {
						r.PrepareStep("server", fmt.Sprintf("bento's server on %s is updating to revision %d", h.Name, to), a.now())
					})
				},
				notUpdated: func(why string) {
					line := fmt.Sprintf("bento's server on %s wasn't updated: %s", h.Name, notUpdatedWhy(why))
					change(func(r *isolation.Run) { r.PrepareStep("server", line, a.now()) })
				},
			})
			if err != nil {
				return err
			}
			defer freshDone()
			if fresh != api {
				api = fresh
				if hello, err := api.Hello(ctx); err == nil && hello.Revision != 0 {
					answered.Store(hello.Revision)
					streams := hello.Revision >= remenvapi.VerifyStreamSince && !live
					if streams {
						live = true
					}
					change(func(r *isolation.Run) {
						r.ServerRevision = hello.Revision
						if streams {
							r.AtEnd = false
						}
					})
				}
			}
			if err := remEnvNetHeld(spec.Network, cmp.Or(answered.Load(), h.Revision), h); err != nil {
				return err
			}
			if spec.WorktreeDir == "" {
				there := cmp.Or(answered.Load(), h.Revision)
				if there != 0 && there < remenvapi.ScratchVerifySince {
					return &remenv.Failed{Sentence: fmt.Sprintf("Verify with no worktree of a space on %s needs bento's server %d there.", h.Name, remenvapi.ScratchVerifySince)}
				}
			}
			building := false
			progress := func(remenv.Progress) {
				if !building {
					building = true
					change(func(r *isolation.Run) {
						r.PrepareStep("image", "Docker on "+h.Name+" is getting the sandbox's image ready", a.now())
					})
				}
			}
			if err := api.PrepareImage(ctx, image.Tag(), image.Dockerfile(), spec.Docker, progress); err != nil {
				return a.remEnvNoDocker(h.ID, err)
			}
			if len(pkgs) > 0 {
				if err := api.PrepareImage(ctx, spec.Image, image.PackagesDockerfile(image.Tag(), pkgs), spec.Docker, progress); err != nil {
					return a.remEnvNoDocker(h.ID, err)
				}
			}
			if !live {
				change(func(r *isolation.Run) { r.Began(a.now()); r.Step = "at-end" })
				checks, err = api.VerifyIsolation(ctx, spec)
				if err == nil && len(checks) == 0 {
					err = remEnvChecksNothing(h.Name)
				}
				return err
			}
			return api.VerifyIsolationLive(ctx, spec, func(e remenv.VerifyEvent) {
				if e.Check != nil {
					checks = append(checks, *e.Check)
				}
				change(func(r *isolation.Run) { remEnvVerifyEvent(r, e, spec.RepoDir, sb, a.now()) })
			})
		}()
		a.post(func() {
			st := a.remEnvsState()
			vr, ok := st.verifyRuns[id]
			if !ok || vr.gen != gen || vr.run.State != isolation.Running {
				return
			}
			now := a.now()
			v := remenv.Isolation{At: now, Worktree: of, Checks: checks}
			if !live && err == nil {
				for _, c := range checks {
					remEnvVerifyEvent(&vr.run, remenv.VerifyEvent{Check: &c}, spec.RepoDir, sb, now)
				}
			}
			if err == nil {
				a.verifyStepTook(id, vr.run.Step, vr.run.StepBegan())
			}
			vr.run.At, vr.run.Preparing = now, ""
			if err != nil {
				f := remEnvVerifyFailed(err, h.Name)
				vr.run.State, vr.run.Err, vr.run.Output = isolation.Failed, remEnvSentenceOn(f.Sentence, h.Name), f.Output
				if f.By != "" {
					vr.run.By, vr.run.Said = f.By, f.Line
					if f.Line == "" {
						vr.run.Quiet = f.Said()
					}
				}
				there := h.Revision
				if cur, ok := a.State.RemEnv(id); ok && cur.Revision != 0 {
					there = cur.Revision
				}
				if n := answered.Load(); n != 0 {
					there = n
				}
				if c := a.RemEnvCarried(h.Facts.Arch); c.Missing == "" {
					vr.run.Bento = c.Version
					if c.Revision > there {
						vr.run.Carries = c.Revision
					}
				}
				v.Err = vr.run.Told()
			} else {
				vr.run.State = isolation.Done
			}
			st.verified[id], st.verifyRuns[id] = v, vr
			a.keepRemEnvUnverified(id, asked, err != nil, now)
		})
	})
}

func notUpdatedWhy(why string) string {
	for _, head := range []string{"Not updated: ", "Not updated. "} {
		if rest, ok := strings.CutPrefix(why, head); ok {
			return rest
		}
	}
	return why
}

func (a *App) keepRemEnvUnverified(id, asked core.ID, failed bool, now time.Time) {
	h, ok := a.State.RemEnv(id)
	switch {
	case !ok:
	case failed:
		a.apply(now, core.SetRemEnvUnverified{ID: id, Unverified: &core.RemEnvUnverified{At: now, Space: asked}})
	case h.Unverified != nil && h.Unverified.Space == asked:
		a.apply(now, core.SetRemEnvUnverified{ID: id})
	}
}

func remEnvVerifyEvent(r *isolation.Run, e remenv.VerifyEvent, folder string, sb core.Sandbox, now time.Time) {
	if len(e.IDs) > 0 {
		r.Checks = isolation.RemEnvChecks(e.IDs, r.On)
	}
	switch e.Preparing {
	case remenv.VerifyScratch:
		r.PrepareStep("scratch", "bento's server on "+r.On+" is making a scratch worktree in "+cmp.Or(folder, remenv.DefaultSandboxDir), now)
	case remenv.VerifySandbox:
		what := "Docker on " + r.On + " is starting a container as an agent's of " + r.Of + " is"
		if r.Space == "" {
			what = "Docker on " + r.On + " is starting a new space's container on the scratch worktree"
		}
		r.PrepareStep(verifySandbox, what, now)
	}
	c := e.Check
	if c == nil {
		return
	}
	if r.From.IsZero() || r.Preparing != "" {
		r.Began(now)
	}
	id := cmp.Or(c.ID, remEnvCheckID(c.Name))
	o := isolation.Blocked
	switch {
	case id == isolation.RemEnvWorktree && c.Held:
		o = isolation.Works
	case id == isolation.RemEnvWorktree:
		o = isolation.Broken
	case !c.Held:
		o = isolation.Through
	}
	why := c.Why
	if why == "" && !c.Held {
		why = c.Detail
	}
	if try := isolation.RemEnvTry(id); try != "" && !c.Held {
		sb.Type = core.SandboxDocker
		o, why = isolation.MacOutcome(sandbox.JudgeOne(probe.Attempt{Name: try, Why: why}, sb, r.Space))
	}
	if id != "" {
		if _, known := isolation.RemEnvCheck(id, r.On); known && !r.Has(id) {
			k, _ := isolation.RemEnvCheck(id, r.On)
			r.Checks = append(r.Checks, k)
		}
	}
	r.Got(cmp.Or(id, c.Name), c.Name, o, why, cmp.Or(c.Place, c.Detail), now)
}

func remEnvCheckID(name string) string {
	switch name {
	case "The agent writes its worktree":
		return isolation.RemEnvWorktree
	case "Its .git pointer is read-only":
		return isolation.RemEnvGitPointer
	case "The repository's config is read-only":
		return isolation.RemEnvRepoConfig
	case "The repository's hooks are read-only":
		return isolation.RemEnvRepoHooks
	case "Its attributes are read-only":
		return isolation.RemEnvRepoAttrs
	case "bento's server is out of reach":
		return isolation.RemEnvServer
	case "No Docker socket":
		return isolation.RemEnvDocker
	case "The account's home is out of sight":
		return isolation.RemEnvHome
	case "No Claude token in its environment":
		return isolation.RemEnvToken
	case "The remote environment's own services are out of reach":
		return isolation.RemEnvNetOwn
	case "The local network is out of reach":
		return isolation.RemEnvNetLocal
	case "The cloud's metadata is out of reach", "No network: the cloud's metadata is out of reach":
		return isolation.RemEnvNetMetadata
	}
	return ""
}

func remEnvVerifyFailed(err error, remEnv string) *remenv.Failed {
	var f *remenv.Failed
	switch {
	case errors.As(err, &f) && f.Sentence != "":
		return f
	case errors.Is(err, remenv.ErrLinkLost) || errors.Is(err, io.EOF):
		return &remenv.Failed{Sentence: "The connection to " + remEnv + " was lost."}
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return &remenv.Failed{Sentence: "The checks didn't run on " + remEnv + ": " + said.Of(err) + "."}
	}
	var ce *remenv.ConnectError
	if errors.As(err, &ce) {
		sentence := "bento couldn't reach its server on " + remEnv + ", so the checks didn't run."
		if said.Why(ce.Output) != "" {
			return remenv.FailedBy(sentence, "ssh", ce.Output, err)
		}
		return &remenv.Failed{Sentence: sentence + " " + remenv.Capital(strings.TrimSuffix(said.Of(err), ".")) + ".", Err: err}
	}
	text := said.Scrub(strings.TrimSpace(err.Error()))
	if text == "" {
		return &remenv.Failed{Sentence: "The checks ended without saying why."}
	}
	if text == remenv.ChecksReportedNothing || text == remenv.ChecksSaidNothing {
		return remEnvChecksNothing(remEnv)
	}
	if rest, ok := strings.CutPrefix(text, "bento's server "); ok {
		return remEnvOwnServerFailed(remEnv, rest)
	}
	if first := text[:1]; first == strings.ToUpper(first) && first != strings.ToLower(first) {
		return remenv.FailedOfWords(text)
	}
	return &remenv.Failed{Sentence: "The checks didn't run on " + remEnv + ".", By: "bento's server", Line: remenv.Line(text, remenv.MaxDetail)}
}

func remEnvChecksNothing(remEnv string) *remenv.Failed {
	return &remenv.Failed{Sentence: "The checks ran on " + remEnv + " and reported nothing."}
}

func remEnvOwnServerFailed(remEnv, rest string) *remenv.Failed {
	if !strings.HasPrefix(rest, "on ") {
		rest = "on " + remEnv + " " + rest
	}
	words := "bento's server " + rest
	if head, line, ok := strings.Cut(words, ". The shell there said: "); ok {
		return &remenv.Failed{Sentence: head + ".", By: "the shell there", Line: remenv.Line(line, remenv.MaxDetail)}
	}
	if !strings.HasSuffix(words, ".") && !strings.Contains(words, " said: ") {
		words += "."
	}
	return remenv.FailedOfWords(words)
}

func remEnvSentenceOn(sentence, remEnv string) string {
	if strings.Contains(sentence, remEnv) {
		return sentence
	}
	if rest, ok := strings.CutSuffix(sentence, "."); ok {
		return rest + " on " + remEnv + "."
	}
	return sentence
}

const verifySandbox = "sandbox"

func usualVerify(step string) string { return "verify:" + step }

func (a *App) verifyStepTook(id core.ID, step string, began time.Time) {
	if step == "" || began.IsZero() {
		return
	}
	a.usual().Add(string(id), usualVerify(step), a.now().Sub(began), a.now())
}
