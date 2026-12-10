package app

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

const DirtyRead = time.Minute

type dirtyEntry struct {
	d      core.Dirty
	readAt time.Time
	busy   bool
	again  bool
	due    bool
	missed bool
}

type dirtyCache struct {
	mu      sync.Mutex
	byWT    map[core.ID]*dirtyEntry
	reading int
}

func (c *dirtyCache) setBusy(e *dirtyEntry, busy bool) {
	if e.busy != busy {
		if busy {
			c.reading++
		} else {
			c.reading--
		}
	}
	e.busy = busy
}

func (c *dirtyCache) wt(id core.ID) *dirtyEntry {
	if c.byWT == nil {
		c.byWT = map[core.ID]*dirtyEntry{}
	}
	e, ok := c.byWT[id]
	if !ok {
		e = &dirtyEntry{}
		c.byWT[id] = e
	}
	return e
}

func (a *App) Dirty(wt core.ID) (core.Dirty, bool) {
	if a.noGitAt(wt) {
		return core.Dirty{}, false
	}
	a.uncommitted.mu.Lock()
	e := a.uncommitted.wt(wt)
	d, start := e.d, !e.d.Known && !e.busy && !e.missed
	if start && a.uncommitted.reading > 0 && wt != a.State.ActiveWorktreeID {
		e.due, start = true, false
	}
	a.uncommitted.mu.Unlock()
	if start {
		a.readDirty(wt)
	}
	return d, d.Known
}

func (a *App) readDirty(wtID core.ID) {
	if a.noGitAt(wtID) {
		return
	}
	dir, ok := a.worktreeDir(wtID)
	if !ok {
		return
	}
	if _, wt, ok := a.worktreeOf(wtID); ok && a.State.RemEnvUnreached(wt) {
		if !a.State.RemEnvGone(wt) {
			a.uncommitted.mu.Lock()
			e := a.uncommitted.wt(wtID)
			e.readAt, e.due, e.missed = a.now(), false, true
			a.uncommitted.mu.Unlock()
			return
		}
		line := a.State.PlaceLine(wt, true)
		a.uncommitted.mu.Lock()
		e := a.uncommitted.wt(wtID)
		e.d, e.readAt, e.due = core.Dirty{Known: true, Err: upperFirst(line) + ".", Line: line}, a.now(), false
		a.uncommitted.mu.Unlock()
		return
	}
	a.uncommitted.mu.Lock()
	e := a.uncommitted.wt(wtID)
	if e.busy {
		e.again = true
		a.uncommitted.mu.Unlock()
		return
	}
	a.uncommitted.setBusy(e, true)
	e.due = false
	a.uncommitted.mu.Unlock()
	a.background(func() {
		d := core.Dirty{Known: true}
		c, err := gitdiff.Count(a.Files, context.Background(), a.gitAt(dir), dir)
		linkLost := errors.Is(err, remenv.ErrLinkLost)
		if err != nil {
			d.Err = upperFirst(gitWhy("", err))
			d.Line = countLine(err)
		} else {
			d.Files, d.Untracked, d.Oldest = c.Files, c.Untracked, c.Oldest
		}
		a.post(func() {
			if err != nil && a.rowsMissed(wtID, err) {
				a.uncommitted.mu.Lock()
				e := a.uncommitted.wt(wtID)
				e.readAt, e.missed = a.now(), true
				a.uncommitted.setBusy(e, false)
				again := e.again
				e.again = false
				a.uncommitted.mu.Unlock()
				if again {
					a.readDirty(wtID)
				}
				return
			}
			if d.Line != "" {
				if _, wt, ok := a.worktreeOf(wtID); ok {
					if line := a.State.PlaceLine(wt, linkLost); line != "" {
						d.Line = line
					}
				}
			}
			a.uncommitted.mu.Lock()
			e := a.uncommitted.wt(wtID)
			moved := e.d.Known && (e.d.Files != d.Files || e.d.Untracked != d.Untracked || !e.d.Oldest.Equal(d.Oldest))
			e.d, e.readAt, e.missed = d, a.now(), false
			a.uncommitted.setBusy(e, false)
			again := e.again
			e.again = false
			a.uncommitted.mu.Unlock()
			if again {
				a.readDirty(wtID)
			}
			if moved {
				a.staleIfLoaded(wtID)
			}
		})
	})
}

func (a *App) dirtyFromChanges(wtID core.ID, ch gitdiff.Changes) {
	a.uncommitted.mu.Lock()
	defer a.uncommitted.mu.Unlock()
	e := a.uncommitted.wt(wtID)
	e.d.Known, e.d.Err, e.d.Line, e.d.Files, e.d.Untracked = true, "", "", len(ch.Files), 0
	for _, f := range ch.Files {
		if f.Kind == gitdiff.Untracked {
			e.d.Untracked++
		}
	}
	if e.d.Files == 0 {
		e.d.Oldest = time.Time{}
	}
}

func (a *App) readAllDirty(now time.Time) {
	a.uncommitted.mu.Lock()
	for _, e := range a.uncommitted.byWT {
		if e.d.Known {
			e.due = true
		}
	}
	a.uncommitted.mu.Unlock()
	if wt, ok := a.State.ActiveWorktree(); ok {
		a.readDirty(wt.ID)
	}
	a.tickDirty(now)
}

func (a *App) tickDirty(now time.Time) {
	if !a.windowFocused {
		return
	}
	if id, ok := a.staleDirty(now); ok {
		a.readDirty(id)
	}
}

func (a *App) staleDirty(now time.Time) (id core.ID, ok bool) {
	var oldest time.Time
	a.uncommitted.mu.Lock()
	defer a.uncommitted.mu.Unlock()
	for _, sp := range a.State.Spaces {
		if sp.NoGit {
			continue
		}
		for _, wt := range sp.Worktrees {
			e, seen := a.uncommitted.byWT[wt.ID]
			if !seen {
				continue
			}
			if e.busy {
				return "", false
			}
			due := e.due || e.d.Known && now.Sub(e.readAt) >= DirtyRead
			if due && (!ok || e.readAt.Before(oldest)) {
				id, oldest, ok = wt.ID, e.readAt, true
			}
		}
	}
	return id, ok
}

func (a *App) nextDirtyWake() (t time.Time, ok bool) {
	if !a.windowFocused {
		return time.Time{}, false
	}
	a.uncommitted.mu.Lock()
	defer a.uncommitted.mu.Unlock()
	for _, sp := range a.State.Spaces {
		if sp.NoGit {
			continue
		}
		for _, wt := range sp.Worktrees {
			e, seen := a.uncommitted.byWT[wt.ID]
			if seen && e.busy {
				return time.Time{}, false
			}
			if !seen || !e.d.Known && !e.due {
				continue
			}
			if w := e.readAt.Add(DirtyRead); !ok || w.Before(t) {
				t, ok = w, true
			}
		}
	}
	return t, ok
}

func (a *App) DirtyKnown(wt core.ID) (core.Dirty, bool) {
	a.uncommitted.mu.Lock()
	defer a.uncommitted.mu.Unlock()
	e, ok := a.uncommitted.byWT[wt]
	if !ok {
		return core.Dirty{}, false
	}
	return e.d, e.d.Known
}
