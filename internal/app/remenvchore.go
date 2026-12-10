package app

import (
	"context"
	"errors"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

type remEnvChoreRun struct {
	chore  core.RemEnvChore
	op     string
	name   string
	notice core.ID
	stop   context.CancelFunc
	again  func()
	anyway *serverAnyway
}

type serverAnyway struct {
	older uint64
	why   string
}

func (a *App) choreAnyway(id core.ID, older uint64, why string) {
	a.post(func() {
		if r := a.remEnvsState().chores[id]; r != nil {
			r.anyway = &serverAnyway{older: older, why: why}
		}
	})
}

func (a *App) choreAgain(id core.ID, again func()) {
	if r := a.remEnvsState().chores[id]; r != nil {
		r.again = again
	}
}

func (a *App) retryRemEnvChore(id core.ID) {
	st := a.remEnvsState()
	again := st.choreRetry[id]
	delete(st.choreRetry, id)
	if again == nil || a.remEnvLive(id).Doing != "" {
		return
	}
	a.dismissRemEnvChores(id)
	again()
}

func usualChore(op, kind string) string { return "chore:" + op + ":" + kind }

func (a *App) beginRemEnvChore(h core.RemEnv, op, doing, title string, stops bool, plan []core.RemEnvChoreStep, timeout time.Duration) (context.Context, context.CancelFunc) {
	st := a.remEnvsState()
	if st.chores == nil {
		st.chores = map[core.ID]*remEnvChoreRun{}
	}
	ctx, cancel := context.WithCancel(context.Background())
	if timeout > 0 {
		ctx, cancel = context.WithTimeout(context.Background(), timeout)
	}
	now := a.now()
	usual := a.usualOf(string(h.ID), func(kind string) string { return usualChore(op, kind) }, now)
	r := &remEnvChoreRun{chore: core.NewRemEnvChore(h.ID, title, stops, plan, usual, now), op: op, name: h.Name, stop: cancel}
	st.chores[h.ID] = r
	l := a.remEnvLive(h.ID)
	l.Doing, l.Chore, l.Said = doing, r.chore.Live(), ""
	return ctx, cancel
}

func (a *App) choreStep(id core.ID, kind string) {
	a.post(func() {
		if r := a.remEnvsState().chores[id]; r != nil {
			r.chore.Begin(kind, a.now())
			a.choreShown(id, r)
		}
	})
}

func (a *App) choreFirst(id core.ID, doing string, step core.RemEnvChoreStep) {
	a.post(func() {
		if r := a.remEnvsState().chores[id]; r != nil {
			r.chore.First(step, a.now())
			a.remEnvLive(id).Doing = doing
			a.choreShown(id, r)
		}
	})
}

func (a *App) choreSaid(id core.ID, p remenv.Progress) {
	line := p.Text
	if line == "" {
		line = p.Step
	}
	a.post(func() {
		if r := a.remEnvsState().chores[id]; r != nil {
			r.chore.Said(line, a.now())
			a.choreShown(id, r)
		}
	})
}

func (a *App) choreShown(id core.ID, r *remEnvChoreRun) {
	now := a.now()
	a.remEnvLive(id).Chore = r.chore.Live()
	if !r.chore.Shown(now) {
		return
	}
	n := r.chore.Running(now)
	if r.notice == "" {
		a.dismissRemEnvChores(id)
		a.apply(now, core.AddNotice{Notice: n})
		r.notice = a.State.Notices[len(a.State.Notices)-1].ID
		return
	}
	if got, ok := a.notice(r.notice); ok {
		n.ID, n.Hidden = r.notice, got.Hidden
		if !sameRunning(got, n) {
			a.apply(now, core.UpdateNotice{Notice: n})
		}
	}
}

func sameRunning(a, b core.Notice) bool {
	if a.Progress == nil || b.Progress == nil || len(a.Progress.Steps) != len(b.Progress.Steps) || (a.Progress.Cancel == nil) != (b.Progress.Cancel == nil) {
		return false
	}
	for i := range a.Progress.Steps {
		x, y := a.Progress.Steps[i], b.Progress.Steps[i]
		if x.State != y.State || x.Line != y.Line || x.Sub != y.Sub {
			return false
		}
	}
	return true
}

func (a *App) dropRemEnvChore(id core.ID) {
	st := a.remEnvsState()
	l := a.remEnvLive(id)
	l.Doing, l.Chore = "", remenv.Chore{}
	if r := st.chores[id]; r != nil {
		delete(st.chores, id)
		r.stop()
	}
	a.dismissRemEnvChores(id)
}

func (a *App) dismissRemEnvChores(id core.ID) {
	for _, n := range append([]core.Notice(nil), a.State.Notices...) {
		if n.RemEnvID == id && n.Kind == core.RemEnvChoreKind {
			a.apply(a.now(), core.DismissNotice{ID: n.ID})
		}
	}
}

func (a *App) endRemEnvChore(id core.ID, err error, title, body, failTitle string) {
	st := a.remEnvsState()
	r := st.chores[id]
	l := a.remEnvLive(id)
	l.Doing, l.Chore = "", remenv.Chore{}
	if r == nil {
		return
	}
	delete(st.chores, id)
	r.stop()
	now := a.now()
	var n core.Notice
	if err != nil {
		n = r.chore.Failed(failTitle, err, r.name, now)
		if r.again != nil && !errors.Is(err, context.Canceled) {
			if st.choreRetry == nil {
				st.choreRetry = map[core.ID]func(){}
			}
			st.choreRetry[id] = r.again
			n.Retry = core.RetryRemEnvChore{ID: id}
		}
		if r.anyway != nil {
			if st.removeAnyway == nil {
				st.removeAnyway = map[core.ID]serverAnyway{}
			}
			st.removeAnyway[id] = *r.anyway
			n.Actions = append(n.Actions, core.NoticeAction{Label: "Remove Anyway…", Cmd: core.RemoveServerAnyway{ID: id}, Plain: true})
		}
	} else {
		n = r.chore.Done(title, body, now)
		n.Until = now.Add(DoneNoticeFor)
	}
	for kind, took := range r.chore.Took() {
		a.usual().Add(string(id), usualChore(r.op, kind), took, a.now())
	}
	if r.notice == "" {
		if err == nil && body == "" {
			return
		}
		a.dismissRemEnvChores(id)
		a.apply(now, core.AddNotice{Notice: n})
		return
	}
	if got, ok := a.notice(r.notice); ok {
		n.ID, n.Hidden = r.notice, got.Hidden && err == nil
		a.apply(now, core.UpdateNotice{Notice: n})
	}
}

func (a *App) tickRemEnvChores() {
	if a.RemEnvs.run == nil {
		return
	}
	for id, r := range a.remEnvsState().chores {
		a.choreShown(id, r)
	}
}

func (a *App) cancelRemEnvChore(id core.ID) {
	if r := a.remEnvsState().chores[id]; r != nil && r.chore.Stops {
		r.stop()
	}
}

func (a *App) remEnvChoreWake() (time.Time, bool) {
	if a.RemEnvs.run == nil {
		return time.Time{}, false
	}
	var t time.Time
	ok := false
	now := a.now()
	for _, r := range a.remEnvsState().chores {
		for _, at := range []time.Time{r.chore.Started.Add(core.WaitShownAfter), r.chore.Started.Add(core.ChoreStopsAfter)} {
			if at.After(now) && (!ok || at.Before(t)) {
				t, ok = at, true
			}
		}
	}
	return t, ok
}
