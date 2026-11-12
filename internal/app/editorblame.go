package app

import (
	"context"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

type blameEntry struct {
	blame   *gitdiff.Blame
	commit  string
	read    bool
	reading bool
	stale   bool
	failed  bool
}

type revEntry struct {
	text    string
	missing bool
	read    bool
}

type editorBlames struct {
	mu      sync.Mutex
	entries map[string]*blameEntry
	revs    map[string]*revEntry
}

func revKey(wt core.ID, rev, path string) string { return fileKey(wt, path) + "\x00" + rev }

func (a *App) Blame(wt core.ID, rev, path string) (b *gitdiff.Blame, ok, failed bool) {
	if a.noGitAt(wt) {
		return nil, false, true
	}
	a.blames.mu.Lock()
	if a.blames.entries == nil {
		a.blames.entries = map[string]*blameEntry{}
	}
	key := revKey(wt, rev, path)
	e, have := a.blames.entries[key]
	if !have {
		e = &blameEntry{}
		a.blames.entries[key] = e
	}
	b, ok, failed = e.blame, e.read && !e.failed, e.read && e.failed
	start := (!e.read || e.stale) && !e.reading
	if start {
		e.reading = true
	}
	known := e.commit
	a.blames.mu.Unlock()
	if start {
		a.readBlame(wt, rev, path, key, known)
	}
	return b, ok, failed
}

func (a *App) readBlame(wt core.ID, rev, path, key, known string) {
	dir, ok := a.worktreeDir(wt)
	if !ok {
		a.blames.mu.Lock()
		e := a.blames.entries[key]
		e.reading, e.read, e.failed = false, true, true
		a.blames.mu.Unlock()
		return
	}
	a.background(func() {
		ctx, r := context.Background(), a.realAt(dir)
		commit, err := rev, error(nil)
		if rev == "" {
			commit, err = gitdiff.Head(ctx, r)
		}
		var b gitdiff.Blame
		if err == nil && commit != known {
			b, err = gitdiff.ReadBlame(ctx, r, commit, path)
		}
		a.post(func() {
			a.blames.mu.Lock()
			defer a.blames.mu.Unlock()
			e, ok := a.blames.entries[key]
			if !ok {
				return
			}
			e.reading, e.stale = false, false
			if commit == known && e.read && err == nil {
				return
			}
			e.read, e.commit, e.failed, e.blame = true, commit, err != nil, nil
			if err == nil {
				e.blame = &b
			}
		})
	})
}

func (a *App) staleBlames(wt core.ID) {
	a.blames.mu.Lock()
	defer a.blames.mu.Unlock()
	prefix := string(wt) + "\x00"
	for k, e := range a.blames.entries {
		if len(k) > len(prefix) && k[:len(prefix)] == prefix && k[len(k)-1] == 0 {
			e.stale = true
		}
	}
}

func (a *App) RevText(wt core.ID, rev, path string) (text string, ok, missing bool) {
	if a.noGitAt(wt) {
		return "", false, true
	}
	a.blames.mu.Lock()
	if a.blames.revs == nil {
		a.blames.revs = map[string]*revEntry{}
	}
	key := revKey(wt, rev, path)
	e, have := a.blames.revs[key]
	if !have {
		e = &revEntry{}
		a.blames.revs[key] = e
	}
	text, ok, missing = e.text, e.read, e.read && e.missing
	a.blames.mu.Unlock()
	if have {
		return text, ok, missing
	}
	dir, found := a.worktreeDir(wt)
	if !found {
		a.blames.mu.Lock()
		e.read, e.missing = true, true
		a.blames.mu.Unlock()
		return "", true, true
	}
	a.background(func() {
		b, gone, err := gitdiff.ShowBytes(a.Files, context.Background(), a.gitAt(dir), dir, rev, path)
		a.post(func() {
			a.blames.mu.Lock()
			defer a.blames.mu.Unlock()
			e.read, e.missing, e.text = true, gone || err != nil, string(b)
		})
	})
	return "", false, false
}

func (a *App) DiffHead(wt core.ID, pr int) (string, bool) {
	if pr > 0 {
		sp, _, ok := a.spaceOfWorktree(wt)
		if !ok {
			return "", false
		}
		a.pulls.mu.Lock()
		defer a.pulls.mu.Unlock()
		e := a.pulls.space(sp.ID).entry(pr)
		return e.changesFor, e.changesOK && e.changesFor != ""
	}
	a.branches.mu.Lock()
	defer a.branches.mu.Unlock()
	e := a.branches.get(wt)
	return e.info.Point.Head, e.loaded && e.info.Err == "" && e.info.Point.Head != ""
}
