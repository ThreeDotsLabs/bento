package app

import (
	"context"
	"fmt"
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

type remEnvFirstUpdate struct {
	done chan struct{}
	err  error
}

type serverFirstSay struct {
	updating   func(to uint64, detail string)
	notUpdated func(why string)
	before     string
	pane       core.ID
	under      bool
}

func (a *App) remEnvServerFirst(ctx context.Context, h core.RemEnv, api remenv.API, say serverFirstSay) (remenv.API, func(), error) {
	var to uint64
	due := false
	before := say.before
	if err := a.onLoop(ctx, func() {
		if say.pane != "" {
			before = a.startBeforeWords(say.pane)
		}
		cur, ok := a.State.RemEnv(h.ID)
		if !ok || a.RemEnvs.Carried == nil {
			return
		}
		c := a.RemEnvCarried(cur.Facts.Arch)
		d, other := remenv.UpdateDue(c, cur.Revision, a.remEnvLive(h.ID).Hello)
		due, to = d && !other, c.Revision
	}); err != nil {
		return nil, nil, err
	}
	if !due {
		return api, noRelease, nil
	}
	hello, err := api.Hello(ctx)
	if err != nil || hello.Revision == 0 || hello.Revision >= to {
		return api, noRelease, nil
	}
	stats, err := api.Stats(ctx, h.Docker)
	if err != nil {
		return api, noRelease, nil
	}
	handsOver := slices.Contains(hello.Capabilities, remenvv1.RemEnv_HandOver_FullMethodName)
	if !handsOver {
		_ = a.onLoop(ctx, func() {
			a.readForUpdate(h.ID, hello, stats)
			if cur, ok := a.State.RemEnv(h.ID); ok {
				a.offerRemEnvUpdate(cur)
			}
		})
		return api, noRelease, nil
	}
	detail := fmt.Sprintf("updating to revision %d", to)
	if stats.Agents > 0 {
		detail += " · its agents keep working"
	}
	say.updating(to, detail)
	uerr := a.sharedServerUpdate(ctx, h.ID, hello, stats, before, say.under)
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}
	var cur core.RemEnv
	why := ""
	if err := a.onLoop(ctx, func() {
		cur, _ = a.State.RemEnv(h.ID)
		if uerr != nil {
			why = a.remEnvLive(h.ID).UpdateNot
		}
	}); err != nil {
		return nil, nil, err
	}
	if uerr != nil {
		if why == "" {
			why = remenv.After("Not updated", uerr)
		}
		say.notUpdated(why)
	}
	fresh, _, release, err := a.remEnvAPIFresh(ctx, cur)
	if err != nil {
		return nil, nil, remEnvServerSilent(h.Name, err)
	}
	return fresh, release, nil
}

func (a *App) readForUpdate(id core.ID, hello remenv.Hello, stats remenv.Stats) {
	l := a.remEnvLive(id)
	if l.Hello.Revision == 0 {
		l.Hello, l.Stats = hello, stats
	}
}

func (a *App) sharedServerUpdate(ctx context.Context, id core.ID, hello remenv.Hello, stats remenv.Stats, before string, under bool) error {
	var w *remEnvFirstUpdate
	if err := a.onLoop(ctx, func() {
		st := a.remEnvsState()
		if w = st.firstUpdates[id]; w != nil {
			return
		}
		if st.firstUpdates == nil {
			st.firstUpdates = map[core.ID]*remEnvFirstUpdate{}
		}
		w = &remEnvFirstUpdate{done: make(chan struct{})}
		st.firstUpdates[id] = w
		a.readForUpdate(id, hello, stats)
		a.updateRemEnvServerUnder(id, under, func(err error) {
			w.err = err
			if err == nil {
				a.noteServerUpdatedByItself(id, hello.Revision, before)
			}
			if a.remEnvsState().firstUpdates[id] == w {
				delete(a.remEnvsState().firstUpdates, id)
			}
			close(w.done)
		})
	}); err != nil {
		return err
	}
	select {
	case <-w.done:
		return w.err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (a *App) startSays(paneID core.ID, run *remEnvRun) serverFirstSay {
	return serverFirstSay{
		pane: paneID,
		updating: func(_ uint64, detail string) {
			a.post(func() { a.serverStepFirst(paneID) })
			run.enter(core.StepServer, detail)
		},
		notUpdated: func(why string) {
			a.post(func() { a.serverStepSaid(paneID, why) })
		},
	}
}

func (a *App) serverStepFirst(paneID core.ID) {
	at := func(steps []core.StartStep) []core.StartStep {
		if slices.ContainsFunc(steps, func(s core.StartStep) bool { return s.Name == core.StepServer }) {
			return steps
		}
		i := 0
		for i < len(steps) && steps[i].Name == core.StepWaiting {
			i++
		}
		return slices.Insert(slices.Clone(steps), i, core.StartStep{Name: core.StepServer})
	}
	if st, ok := a.startOf(paneID); ok && st.Active() {
		st.Steps = at(st.Steps)
		a.setStart(a.now(), paneID, st)
		return
	}
	if _, _, p, ok := a.State.Pane(paneID); ok && p.Sandbox.Phase == core.PhasePreparing {
		ps := p.Sandbox
		ps.Steps = at(ps.Steps)
		a.apply(a.now(), core.SetPaneSandbox{PaneID: paneID, Sandbox: ps})
	}
}

func (a *App) serverStepSaid(paneID core.ID, why string) {
	now := a.now()
	end := func(steps []core.StartStep) []core.StartStep {
		steps = slices.Clone(steps)
		for i := range steps {
			if steps[i].Name == core.StepServer && steps[i].State == core.StepNow {
				steps[i].State, steps[i].Took, steps[i].Detail = core.StepFailed, now.Sub(steps[i].Began), why
			}
		}
		return steps
	}
	if st, ok := a.startOf(paneID); ok && st.Active() {
		st.Steps = end(st.Steps)
		a.setStart(now, paneID, st)
		return
	}
	if _, _, p, ok := a.State.Pane(paneID); ok && p.Sandbox.Phase == core.PhasePreparing {
		ps := p.Sandbox
		ps.Steps = end(ps.Steps)
		a.apply(now, core.SetPaneSandbox{PaneID: paneID, Sandbox: ps})
	}
}

func (a *App) serverOlder(id core.ID) string {
	h, ok := a.State.RemEnv(id)
	if !ok || a.RemEnvs.Carried == nil || h.Revision == 0 {
		return ""
	}
	c := a.RemEnvCarried(h.Facts.Arch)
	if c.Missing != "" || c.Revision <= h.Revision {
		return ""
	}
	return remenv.OlderServer(h.Revision, c.Revision)
}

func (a *App) startBeforeWords(paneID core.ID) string {
	sp, _, p, ok := a.State.Pane(paneID)
	if !ok {
		return "before a start"
	}
	what := "a shell"
	if p.Kind == core.PaneAgent {
		what = a.paneAgentKind(paneID).Name()
	}
	return "before starting " + what + " in " + sp.Name
}

func (a *App) noteServerUpdatedByItself(id core.ID, from uint64, before string) {
	h, ok := a.State.RemEnv(id)
	if !ok {
		return
	}
	to := h.Revision
	if to == 0 || to == from {
		return
	}
	a.apply(a.now(), core.RecordSettingsChanges{Changes: []core.SettingsChange{{
		Kind: core.ChangeOfSetting, Key: core.RemEnvServerKey(id), Label: "bento's server on " + h.Name,
		Before: fmt.Sprintf("revision %d", from), After: fmt.Sprintf("revision %d", to), By: core.SetByItself, Why: before,
	}}})
}
