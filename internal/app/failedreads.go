package app

import (
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

type viewRead struct {
	of, dir string
	link    linkMark
	again   bool
}

type failedRead struct {
	viewRead
	err    error
	missed bool
	at     time.Time
}

type linkMark struct {
	answers int
	isRead  bool
}

func (a *App) linkMark(dir string) linkMark {
	id, _, ok := remEnvSplit(dir)
	if !ok {
		return linkMark{}
	}
	h, ok := a.State.RemEnv(core.ID(id))
	return linkMark{answers: a.remEnvsState().answers[core.ID(id)], isRead: ok && remEnvIsRead(h)}
}

func (a *App) viewDir(wt core.ID, pr int) string {
	if pr > 0 {
		sp, _, _ := a.spaceOfWorktree(wt)
		return expandHome(a.Files, sp.Path)
	}
	dir, _ := a.worktreeDir(wt)
	return dir
}

func (a *App) startViewRead(of, dir string, last *failedRead) viewRead {
	return viewRead{of: of, dir: dir, link: a.linkMark(dir), again: last != nil && last.missed && last.of == of && last.dir == dir}
}

func (a *App) viewReadFailed(r viewRead, err error) *failedRead {
	if err == nil {
		return nil
	}
	f := &failedRead{viewRead: r, err: err, missed: remenv.LinkFailed(err), at: a.now()}
	if id, _, ok := remEnvSplit(r.dir); ok && f.missed && r.link == a.linkMark(r.dir) {
		a.reachFromReads(core.ID(id), err)
	}
	return f
}

func (a *App) stillFailed(f *failedRead, of, dir string) bool {
	switch {
	case f == nil || f.of != of || f.dir != dir:
		return false
	case !f.missed:
		return a.now().Sub(f.at) < readEvery
	case f.link == a.linkMark(dir):
		return true
	}
	return f.again && a.now().Sub(f.at) < readEvery
}

func (a *App) readFailedAgain(wt core.ID) {
	a.branches.mu.Lock()
	if e, ok := a.branches.byWT[wt]; ok {
		e.failed = nil
	}
	a.branches.mu.Unlock()
	prefix := string(wt) + "\x00"
	a.texts.mu.Lock()
	for k, e := range a.texts.entries {
		if strings.HasPrefix(k, prefix) {
			e.failed = nil
		}
	}
	a.texts.mu.Unlock()
	a.images.mu.Lock()
	for k, e := range a.images.entries {
		if strings.HasPrefix(k, prefix) {
			e.failed = nil
		}
	}
	a.images.mu.Unlock()
}
