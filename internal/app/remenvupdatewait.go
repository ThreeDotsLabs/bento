package app

import (
	"errors"
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

type remEnvUpdateWait struct {
	run          *core.RemEnvUpdateRun
	noticeID     core.ID
	until, since time.Time
	known, blind []string
	tried        time.Time
	trying       bool
	woke         time.Time
	ended        func(error)
}

const remEnvWaitBlindEvery = 2 * time.Minute

const remEnvWaitTryGap = time.Minute

const remEnvWaitLookEvery = 5 * time.Second

var macSlept = func(woke time.Time) bool {
	return time.Now().Round(0).Sub(woke.Round(0))-time.Since(woke) > time.Minute
}

func (a *App) waitRemEnvUpdate(id core.ID, run *core.RemEnvUpdateRun, noticeID core.ID, refused *remenv.RefusedStreaming, ended func(error), at time.Time) *remEnvUpdateWait {
	hr := a.remEnvsState()
	if hr.updateWaits == nil {
		hr.updateWaits = map[core.ID]*remEnvUpdateWait{}
	}
	w := hr.updateWaits[id]
	if w == nil {
		w = &remEnvUpdateWait{until: at.Add(core.RemEnvUpdateWaitFor), since: at}
		hr.updateWaits[id] = w
	}
	w.run, w.noticeID, w.ended, w.tried, w.trying, w.woke = run, noticeID, ended, at, false, time.Now()
	w.known, w.blind = nil, nil
	for _, t := range refused.Terms {
		if named, _ := a.State.RemEnvTermTitles(id, []string{t}); len(named) > 0 {
			w.known = append(w.known, t)
		} else {
			w.blind = append(w.blind, t)
		}
	}
	return w
}

func (a *App) remEnvWaiting(id core.ID) *remEnvUpdateWait {
	if a.RemEnvs.run == nil {
		return nil
	}
	return a.remEnvsState().updateWaits[id]
}

func (a *App) tickRemEnvWaits(now time.Time) {
	if a.RemEnvs.run == nil {
		return
	}
	for id, w := range a.remEnvsState().updateWaits {
		if w.trying {
			continue
		}
		busy := a.State.RemEnvTermsWorking(id, w.known)
		run := *w.run
		run.Streaming, _ = a.State.RemEnvTermTitles(id, busy)
		run.StreamingOthers = len(w.blind)
		switch {
		case macSlept(w.woke):
			a.endRemEnvWait(id, w, run.SleptThrough(now), errors.New("this Mac slept while the update waited"))
		case !now.Before(w.until):
			a.endRemEnvWait(id, w, run.WaitedOut(now), errors.New("the agents there worked through the update's wait"))
		case len(busy) == 0 && now.Sub(w.tried) >= remEnvWaitTryGap && (len(w.blind) == 0 || now.Sub(w.tried) >= remEnvWaitBlindEvery):
			a.tryRemEnvWait(id, w)
		default:
			w.woke = time.Now()
			if !slices.Equal(run.Streaming, w.run.Streaming) {
				*w.run = run
				a.showRemEnvWait(id, w, now)
			}
		}
	}
}

func (a *App) showRemEnvWait(id core.ID, w *remEnvUpdateWait, at time.Time) {
	n := w.run.StillWaiting(at)
	if got, ok := a.notice(w.noticeID); ok {
		n.ID, n.Hidden = w.noticeID, got.Hidden
		a.apply(at, core.UpdateNotice{Notice: n})
	}
	l := a.remEnvLive(id)
	l.Doing, l.Chore = w.run.Doing(), remenv.Chore{Who: "bento waits for the agents there to finish their answers", Since: w.since}
	l.UpdateWaits, l.UpdateNot = true, ""
}

func (a *App) tryRemEnvWait(id core.ID, w *remEnvUpdateWait) {
	w.trying = true
	l := a.remEnvLive(id)
	l.Doing, l.Chore, l.UpdateWaits = "", remenv.Chore{}, false
	a.updateRemEnvServerUnder(id, false, w.ended)
}

func (a *App) endRemEnvWait(id core.ID, w *remEnvUpdateWait, n core.Notice, why error) {
	delete(a.remEnvsState().updateWaits, id)
	at := a.now()
	if got, ok := a.notice(w.noticeID); ok {
		n.ID = w.noticeID
		if got.Hidden {
			a.apply(at, core.SetNoticeHidden{ID: w.noticeID, Hidden: false})
		}
		a.apply(at, core.UpdateNotice{Notice: n})
		a.settleRemEnvRuns(at)
	}
	l := a.remEnvLive(id)
	l.Doing, l.Chore, l.UpdateWaits = "", remenv.Chore{}, false
	l.UpdateNot = core.PageWords(n.Body)
	if w.ended != nil {
		w.ended(why)
	}
}

func (a *App) stopRemEnvWait(id core.ID) {
	w := a.remEnvWaiting(id)
	if w == nil || w.trying {
		return
	}
	delete(a.remEnvsState().updateWaits, id)
	a.apply(a.now(), core.DismissNotice{ID: w.noticeID})
	l := a.remEnvLive(id)
	l.Doing, l.Chore, l.UpdateWaits = "", remenv.Chore{}, false
	if w.ended != nil {
		w.ended(errors.New("the user stopped waiting for the agents there: the update didn't run"))
	}
}

func (a *App) remEnvWaitWake() (time.Time, bool) {
	if a.RemEnvs.run == nil || len(a.remEnvsState().updateWaits) == 0 {
		return time.Time{}, false
	}
	return a.now().Add(remEnvWaitLookEvery), true
}
