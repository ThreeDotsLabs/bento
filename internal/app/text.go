package app

import (
	"context"
	"fmt"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

type textCache struct {
	mu      sync.Mutex
	entries map[string]*textEntry
}

type textEntry struct {
	version string
	lines   []string
	ok      bool
	reading bool
	failed  *failedRead
}

const textLimit = 64

func (a *App) DiffText(wt core.ID, pr int, branch bool, scope core.CommitScope, path, version string) ([]string, bool) {
	if a.noGitAt(wt) {
		return nil, false
	}
	key := fmt.Sprintf("%s\x00%d\x00%t\x00%s\x00%s", wt, pr, branch, scope.To, path)
	a.texts.mu.Lock()
	if a.texts.entries == nil {
		a.texts.entries = map[string]*textEntry{}
	}
	e, have := a.texts.entries[key]
	if !have {
		if len(a.texts.entries) >= textLimit {
			clear(a.texts.entries)
		}
		e = &textEntry{}
		a.texts.entries[key] = e
	}
	if e.ok && e.version == version {
		lines := e.lines
		a.texts.mu.Unlock()
		return lines, true
	}
	last := e.failed
	start := !e.reading && (last == nil || !a.stillFailed(last, version, a.viewDir(wt, pr)))
	if start {
		e.reading = true
	}
	a.texts.mu.Unlock()
	if start {
		dir, rev, ok := a.textSource(wt, pr, branch, scope)
		if !ok {
			a.texts.mu.Lock()
			e.reading = false
			a.texts.mu.Unlock()
			return nil, false
		}
		read := a.startViewRead(version, dir, last)
		a.background(func() {
			lines, err := gitdiff.ShowFile(a.Files, context.Background(), a.gitAt(dir), dir, rev, path)
			a.post(func() {
				failed := a.viewReadFailed(read, err)
				a.texts.mu.Lock()
				defer a.texts.mu.Unlock()
				e.reading = false
				e.version, e.lines, e.ok, e.failed = version, lines, err == nil, failed
			})
		})
	}
	return nil, false
}

func (a *App) textSource(wt core.ID, pr int, branch bool, scope core.CommitScope) (dir, rev string, ok bool) {
	switch {
	case !scope.All() && pr == 0:
		dir, ok := a.worktreeDir(wt)
		return dir, scope.To, ok
	case !scope.All():
		dir, _, _, ok := a.reviewRange(wt, pr)
		return dir, scope.To, ok
	case pr > 0:
		sp, _, ok := a.spaceOfWorktree(wt)
		if !ok {
			return "", "", false
		}
		a.pulls.mu.Lock()
		head := a.pulls.space(sp.ID).entry(pr).head
		a.pulls.mu.Unlock()
		return expandHome(a.Files, sp.Path), head, head != ""
	case branch:
		dir, ok := a.worktreeDir(wt)
		if !ok {
			return "", "", false
		}
		a.branches.mu.Lock()
		head := a.branches.get(wt).info.Point.Head
		a.branches.mu.Unlock()
		return dir, head, head != ""
	}
	dir, ok = a.worktreeDir(wt)
	return dir, "", ok
}
