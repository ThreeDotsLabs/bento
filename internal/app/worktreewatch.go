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
	common   map[string]string
	stamp    map[string]time.Time
	listed   map[string]bool
	due      map[core.ID]time.Time
	listing  map[string]bool
	again    map[string]bool
	held     bool
}

func (w *worktreeWatch) init() {
	if w.common == nil {
		w.common, w.stamp, w.listed = map[string]string{}, map[string]time.Time{}, map[string]bool{}
		w.due, w.listing, w.again = map[core.ID]time.Time{}, map[string]bool{}, map[string]bool{}
	}
}

func ownPlace(p listPlace) bool { return p.own }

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
		a.listWorktreesQuietly(id, ownPlace)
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
		id        core.ID
		key       string
		checkouts []string
		common    string
		stamp     time.Time
		ok        bool
	}
	var looks []look
	for _, sp := range a.State.Spaces {
		if sp.Path == "" || sp.NoGit {
			continue
		}
		for _, p := range a.placesOf(sp) {
			if !reached(a.Files, p.checkouts[0]) {
				continue
			}
			key := p.key(sp.ID)
			looks = append(looks, look{id: sp.ID, key: key, checkouts: p.checkouts, common: a.wtWatch.common[key]})
		}
	}
	a.wtWatch.looking = len(looks) > 0
	if len(looks) == 0 {
		return
	}
	a.wtWatch.checking = true
	a.background(func() {
		for i := range looks {
			l := &looks[i]
			for _, dir := range l.checkouts {
				if l.common != "" {
					break
				}
				r, err := a.gitRepo(dir)
				if err != nil {
					continue
				}
				if p, err := r.Paths(context.Background()); err == nil && p.CommonDir != "" {
					l.common = p.CommonDir
				}
			}
			if l.common == "" {
				continue
			}
			if info, err := a.Files.Stat(filepath.Join(l.common, "worktrees")); err == nil {
				l.stamp = info.ModTime()
			}
			l.ok = true
		}
		a.post(func() {
			a.wtWatch.checking = false
			list := map[core.ID]map[string]bool{}
			for _, l := range looks {
				if !l.ok {
					continue
				}
				if _, still := a.State.Space(l.id); !still {
					continue
				}
				a.wtWatch.common[l.key] = l.common
				before, seen := a.wtWatch.stamp[l.key]
				a.wtWatch.stamp[l.key] = l.stamp
				if seen && !before.Equal(l.stamp) || !seen && !a.wtWatch.listed[l.key] {
					if list[l.id] == nil {
						list[l.id] = map[string]bool{}
					}
					list[l.id][l.key] = true
				}
			}
			for id, keys := range list {
				a.listWorktreesQuietly(id, func(p listPlace) bool { return keys[p.key(id)] })
			}
		})
	})
}

func (a *App) listWorktreesQuietly(spaceID core.ID, pick func(listPlace) bool) {
	a.wtWatch.init()
	sp, ok := a.State.Space(spaceID)
	if !ok || sp.Path == "" || sp.NoGit {
		return
	}
	for _, p := range a.placesOf(sp) {
		if pick(p) {
			a.listPlaceQuietly(sp, p)
		}
	}
}

func (a *App) listPlaceQuietly(sp core.Space, p listPlace) {
	spaceID, key := sp.ID, p.key(sp.ID)
	if a.wtWatch.held {
		return
	}
	if a.wtWatch.listing[key] {
		a.wtWatch.again[key] = true
		return
	}
	a.wtWatch.listing[key] = true
	a.background(func() {
		got := a.listSpace([]listPlace{p})
		a.post(func() {
			delete(a.wtWatch.listing, key)
			if _, still := a.State.Space(spaceID); !still {
				return
			}
			if got.err != nil {
				log.Printf("listing the worktrees of %s: %v", sp.Name, got.err)
			}
			a.noteListed(spaceID, got.places)
			if len(got.found) > 0 || len(got.listed) > 0 {
				a.apply(a.now(), core.ImportWorktrees{SpaceID: spaceID, Found: got.found, Listed: got.listed, By: core.ImportByWatch})
			}
			if a.wtWatch.again[key] {
				delete(a.wtWatch.again, key)
				a.listWorktreesQuietly(spaceID, func(q listPlace) bool { return q.key(spaceID) == key })
			}
		})
	})
}

const goneWords = "removed outside bento: git no longer lists it; it leaves when its tabs close"
