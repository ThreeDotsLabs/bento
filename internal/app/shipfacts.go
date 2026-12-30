package app

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/shipleft"
)

const shipReadWait = 10 * time.Second

func (a *App) filesReadSince(wt core.ID, t time.Time) bool {
	a.uncommitted.mu.Lock()
	defer a.uncommitted.mu.Unlock()
	d := a.uncommitted.wt(wt)
	return d.d.Known && !d.busy && !d.again && !d.readAt.Before(t)
}

func (a *App) commitsReadSince(wt core.ID, t time.Time) bool {
	a.fresh.mu.Lock()
	defer a.fresh.mu.Unlock()
	f := a.fresh.wt(wt)
	return f.f.Known && !f.busy && !f.again && !f.readAt.Before(t)
}

func (a *App) gitReadSince(wt core.ID, t time.Time) bool {
	return a.filesReadSince(wt, t) && a.commitsReadSince(wt, t)
}

type lateFiles struct{ *App }

func (r lateFiles) Dirty(wt core.ID) (core.Dirty, bool) {
	d, ok := r.App.Dirty(wt)
	if last := r.uncommitted.lastCount(wt); last == nil || last.Head == "" {
		return d, ok
	} else if head := r.fresh.headOf(wt); head == "" || head == last.Head {
		return d, ok
	}
	return core.Dirty{Known: true}, ok
}

func (a *App) shipListSince(wt core.ID, t time.Time) bool {
	sp, _, ok := a.worktreeOf(wt)
	if !ok {
		return true
	}
	a.pulls.mu.Lock()
	defer a.pulls.mu.Unlock()
	s := a.pulls.space(sp.ID)
	return !s.loading && !s.again && (!s.loaded || !s.list.ReadAt.Before(t) || !a.mayReadLocked(s.host))
}

func (a *App) LookAgain(wt core.ID) {
	a.uncommitted.mu.Lock()
	files := !a.uncommitted.wt(wt).busy
	a.uncommitted.mu.Unlock()
	a.fresh.mu.Lock()
	commits := !a.fresh.wt(wt).busy
	a.fresh.mu.Unlock()
	if files {
		a.readDirty(wt)
	}
	if commits {
		a.readFreshness(wt)
	}
}

func (a *App) lookToShip(wt core.ID) {
	if a.shipLooks == nil {
		a.shipLooks = map[core.ID]time.Time{}
	}
	if _, looks := a.shipLooks[wt]; looks {
		return
	}
	a.shipLooks[wt] = a.now()
	a.readDirty(wt)
	a.readFreshness(wt)
}

func (a *App) tickShipLooks(now time.Time) {
	for id, since := range a.shipLooks {
		if !a.gitReadSince(id, since) && now.Sub(since) < shipReadWait {
			continue
		}
		delete(a.shipLooks, id)
		wt, ok := a.State.Worktree(id)
		if !ok {
			continue
		}
		facts, _ := shipleft.In(a.State, a, id)
		if left := facts.Left(); left.Commit || left.Push {
			a.apply(now, core.ShipWorktree{WorktreeID: id})
			continue
		}
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: upperFirst(facts.NothingWords(wt.WorkPlace())), Info: true}})
	}
}

func (a *App) nextShipReadWake() (t time.Time, ok bool) {
	for _, since := range a.shipLooks {
		if w := since.Add(shipReadWait); !ok || w.Before(t) {
			t, ok = w, true
		}
	}
	for item, wait := range a.shipAsks.waits {
		if at, due := wait.wakes(); due && a.askGoes(wait.agent, item) && (!ok || at.Before(t)) {
			t, ok = at, true
		}
	}
	return t, ok
}
