package app

import (
	"context"
	"fmt"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

type commitsCache struct {
	mu      sync.Mutex
	logs    map[string]*logEntry
	scopes  map[string]*scopeEntry
	shown   map[string]*shownEntry
	named   map[string]namedEntry
	reading map[string]bool
	log     logCaches
}

type logEntry struct {
	commits []gitdiff.Commit
}

type scopeEntry struct {
	changes gitdiff.Changes
	diffs   map[string]gitdiff.FileDiff
}

func (a *App) reviewRange(wt core.ID, pr int) (dir, base, head string, ok bool) {
	if pr > 0 {
		sp, _, ok := a.spaceOfWorktree(wt)
		if !ok {
			return "", "", "", false
		}
		a.pulls.mu.Lock()
		e := a.pulls.space(sp.ID).entry(pr)
		base, head = e.base, e.head
		a.pulls.mu.Unlock()
		return expandHome(a.Files, sp.Path), base, head, base != "" && head != ""
	}
	dir, ok = a.worktreeDir(wt)
	if !ok {
		return "", "", "", false
	}
	a.branches.mu.Lock()
	p := a.branches.get(wt).info.Point
	a.branches.mu.Unlock()
	return dir, p.MergeBase, p.Head, p.MergeBase != "" && p.Head != ""
}

func (a *App) readOnce(key string, read func() func()) {
	a.commits.mu.Lock()
	if a.commits.reading == nil {
		a.commits.reading = map[string]bool{}
	}
	if a.commits.reading[key] {
		a.commits.mu.Unlock()
		return
	}
	a.commits.reading[key] = true
	a.commits.mu.Unlock()
	a.background(func() {
		apply := read()
		a.post(func() {
			a.commits.mu.Lock()
			delete(a.commits.reading, key)
			apply()
			a.commits.mu.Unlock()
		})
	})
}

func (a *App) ReviewCommits(wt core.ID, pr int) ([]gitdiff.Commit, bool) {
	if a.noGitAt(wt) {
		return nil, false
	}
	dir, base, head, ok := a.reviewRange(wt, pr)
	if !ok {
		return nil, false
	}
	key := dir + "\x00" + base + "\x00" + head
	if pr > 0 {
		key = "paths\x00" + key
	}
	a.commits.mu.Lock()
	e, have := a.commits.logs[key]
	a.commits.mu.Unlock()
	if have {
		return e.commits, true
	}
	a.readOnce("log\x00"+key, func() func() {
		log := gitdiff.Log
		if pr > 0 {
			log = gitdiff.LogPaths
		}
		commits, err := log(context.Background(), a.gitAt(dir), base, head)
		return func() {
			if err != nil {
				return
			}
			if a.commits.logs == nil || len(a.commits.logs) > 32 {
				a.commits.logs = map[string]*logEntry{}
			}
			a.commits.logs[key] = &logEntry{commits: commits}
		}
	})
	return nil, false
}

func (a *App) scope(wt core.ID, pr int, s core.CommitScope) (dir, key string, ok bool) {
	dir, _, _, ok = a.reviewRange(wt, pr)
	if !ok || s.All() {
		return "", "", false
	}
	return dir, fmt.Sprintf("%s\x00%s\x00%s\x00%t", dir, s.From, s.To, s.Remerge), true
}

func (a *App) scopeChanges(dir string, s core.CommitScope) (gitdiff.Changes, error) {
	if s.Remerge {
		return gitdiff.RemergeChanges(context.Background(), a.realAt(dir), s.To)
	}
	return gitdiff.RangeChanges(context.Background(), a.gitAt(dir), s.From, s.To)
}

func (a *App) scopeDiff(dir string, s core.CommitScope, path string) (gitdiff.FileDiff, error) {
	if s.Remerge {
		return gitdiff.RemergeDiff(context.Background(), a.realAt(dir), s.To, path)
	}
	return gitdiff.RangeDiff(context.Background(), a.gitAt(dir), s.From, s.To, path)
}

func (a *App) ScopeChanges(wt core.ID, pr int, s core.CommitScope) (gitdiff.Changes, bool) {
	if a.noGitAt(wt) {
		return gitdiff.Changes{}, false
	}
	dir, key, ok := a.scope(wt, pr, s)
	if !ok {
		return gitdiff.Changes{}, false
	}
	a.commits.mu.Lock()
	e, have := a.commits.scopes[key]
	a.commits.mu.Unlock()
	if have {
		return e.changes, true
	}
	a.readOnce("scope\x00"+key, func() func() {
		ch, err := a.scopeChanges(dir, s)
		return func() {
			if err != nil {
				return
			}
			if a.commits.scopes == nil || len(a.commits.scopes) > 32 {
				a.commits.scopes = map[string]*scopeEntry{}
			}
			a.commits.scopes[key] = &scopeEntry{changes: ch, diffs: map[string]gitdiff.FileDiff{}}
		}
	})
	return gitdiff.Changes{}, false
}

func (a *App) ScopeDiff(wt core.ID, pr int, s core.CommitScope, path string) (gitdiff.FileDiff, bool) {
	if a.noGitAt(wt) {
		return gitdiff.FileDiff{}, false
	}
	dir, key, ok := a.scope(wt, pr, s)
	if !ok {
		return gitdiff.FileDiff{}, false
	}
	a.commits.mu.Lock()
	e, have := a.commits.scopes[key]
	var d gitdiff.FileDiff
	var got bool
	if have {
		d, got = e.diffs[path]
	}
	a.commits.mu.Unlock()
	if got {
		return d, true
	}
	if !have {
		a.ScopeChanges(wt, pr, s)
		return gitdiff.FileDiff{}, false
	}
	a.readOnce("diff\x00"+key+"\x00"+path, func() func() {
		d, err := a.scopeDiff(dir, s, path)
		return func() {
			if e, ok := a.commits.scopes[key]; ok && err == nil {
				e.diffs[path] = d
			}
		}
	})
	return gitdiff.FileDiff{}, false
}
