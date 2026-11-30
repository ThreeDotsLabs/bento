package app

import (
	"context"
	"log"
	"path/filepath"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const WorktreeCheck = 30 * time.Second

type worktreeWatch struct {
	checked  time.Time
	checking bool
	looking  bool
	common   map[core.ID]string
	stamp    map[core.ID]time.Time
	due      map[core.ID]time.Time
	listing  map[core.ID]bool
	again    map[core.ID]bool
}

func (w *worktreeWatch) init() {
	if w.common == nil {
		w.common, w.stamp = map[core.ID]string{}, map[core.ID]time.Time{}
		w.due, w.listing, w.again = map[core.ID]time.Time{}, map[core.ID]bool{}, map[core.ID]bool{}
	}
}

func isWorktreeEntry(rel string) bool {
	rest, ok := strings.CutPrefix(rel, ".git/worktrees")
	if !ok {
		return false
	}
	return rest == "" || rest[0] == '/' && !strings.Contains(rest[1:], "/")
}

func (a *App) worktreesTouched(now time.Time, spaceID core.ID) {
	a.wtWatch.init()
	if _, ok := a.wtWatch.due[spaceID]; !ok {
		a.wtWatch.due[spaceID] = now.Add(WatchCoalesce)
	}
}

func (a *App) tickWorktreeWatch(now time.Time) {
	a.wtWatch.init()
	for id, due := range a.wtWatch.due {
		if now.Before(due) {
			continue
		}
		delete(a.wtWatch.due, id)
		a.listWorktreesQuietly(id)
	}
	if now.Sub(a.wtWatch.checked) >= WorktreeCheck {
		a.checkWorktreeStamps(now)
	}
}

func (a *App) worktreeWatchWake() (time.Time, bool) {
	var t time.Time
	ok := false
	for _, due := range a.wtWatch.due {
		if !ok || due.Before(t) {
			t, ok = due, true
		}
	}
	if a.wtWatch.looking && !a.wtWatch.checked.IsZero() && !a.wtWatch.checking {
		if next := a.wtWatch.checked.Add(WorktreeCheck); !ok || next.Before(t) {
			t, ok = next, true
		}
	}
	return t, ok
}

func (a *App) checkWorktreeStamps(now time.Time) {
	a.wtWatch.init()
	a.wtWatch.checked = now
	if a.wtWatch.checking {
		return
	}
	type look struct {
		id          core.ID
		dir, common string
		stamp       time.Time
		ok          bool
	}
	var looks []look
	for _, sp := range a.State.Spaces {
		if sp.Path == "" || sp.NoGit {
			continue
		}
		looks = append(looks, look{id: sp.ID, dir: expandHome(a.Files, sp.Path), common: a.wtWatch.common[sp.ID]})
	}
	a.wtWatch.looking = len(looks) > 0
	if len(looks) == 0 {
		return
	}
	a.wtWatch.checking = true
	a.background(func() {
		for i := range looks {
			l := &looks[i]
			if l.common == "" {
				r, err := a.gitRepo(l.dir)
				if err != nil {
					continue
				}
				p, err := r.Paths(context.Background())
				if err != nil || p.CommonDir == "" {
					continue
				}
				l.common = p.CommonDir
			}
			if info, err := a.Files.Stat(filepath.Join(l.common, "worktrees")); err == nil {
				l.stamp = info.ModTime()
			}
			l.ok = true
		}
		a.post(func() {
			a.wtWatch.checking = false
			for _, l := range looks {
				if !l.ok {
					continue
				}
				if _, still := a.State.Space(l.id); !still {
					continue
				}
				a.wtWatch.common[l.id] = l.common
				before, seen := a.wtWatch.stamp[l.id]
				a.wtWatch.stamp[l.id] = l.stamp
				if seen && !before.Equal(l.stamp) {
					a.listWorktreesQuietly(l.id)
				}
			}
		})
	})
}

func (a *App) listWorktreesQuietly(spaceID core.ID) {
	a.wtWatch.init()
	sp, ok := a.State.Space(spaceID)
	if !ok || sp.Path == "" || sp.NoGit {
		return
	}
	if a.wtWatch.listing[spaceID] {
		a.wtWatch.again[spaceID] = true
		return
	}
	a.wtWatch.listing[spaceID] = true
	dir := expandHome(a.Files, sp.Path)
	tool := a.Worktrees
	a.background(func() {
		list, err := tool.List(dir)
		found := make([]core.WorktreeInfo, 0, len(list))
		for _, w := range list {
			found = append(found, core.WorktreeInfo{Branch: w.Branch, Path: w.Path, Main: w.Main})
		}
		a.post(func() {
			delete(a.wtWatch.listing, spaceID)
			if _, still := a.State.Space(spaceID); !still {
				return
			}
			if err != nil {
				log.Printf("listing the worktrees of %s: %v", sp.Name, err)
			} else {
				a.apply(a.now(), core.ImportWorktrees{SpaceID: spaceID, Found: found, By: core.ImportByWatch})
			}
			if a.wtWatch.again[spaceID] {
				delete(a.wtWatch.again, spaceID)
				a.listWorktreesQuietly(spaceID)
			}
		})
	})
}

const goneWords = "removed outside bento: git no longer lists it; it leaves when its tabs close"
