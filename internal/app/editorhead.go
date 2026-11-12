package app

import (
	"context"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

type headEntry struct {
	text    string
	missing bool
	commit  string
	read    bool
	reading bool
	stale   bool
}

type editorHeads struct {
	mu      sync.Mutex
	entries map[string]*headEntry
}

func (a *App) HeadText(wt core.ID, path string) (string, bool) {
	if a.noGitAt(wt) {
		return "", false
	}
	a.heads.mu.Lock()
	if a.heads.entries == nil {
		a.heads.entries = map[string]*headEntry{}
	}
	e, ok := a.heads.entries[fileKey(wt, path)]
	if !ok {
		e = &headEntry{}
		a.heads.entries[fileKey(wt, path)] = e
	}
	text, have := e.text, e.read && !e.missing
	start := (!e.read || e.stale) && !e.reading
	if start {
		e.reading = true
	}
	known := e.commit
	a.heads.mu.Unlock()
	if start {
		a.readHead(wt, path, known)
	}
	return text, have
}

func (a *App) HeadTextRead(wt core.ID, path string) bool {
	a.heads.mu.Lock()
	defer a.heads.mu.Unlock()
	e, ok := a.heads.entries[fileKey(wt, path)]
	return ok && e.read
}

func (a *App) readHead(wt core.ID, path, known string) {
	if a.noGitAt(wt) {
		return
	}
	dir, ok := a.worktreeDir(wt)
	if !ok {
		a.heads.mu.Lock()
		e := a.heads.entries[fileKey(wt, path)]
		e.reading, e.read, e.missing = false, true, true
		a.heads.mu.Unlock()
		return
	}
	a.background(func() {
		ctx, r := context.Background(), a.gitAt(dir)
		commit, err := gitdiff.Head(ctx, r)
		var b []byte
		missing := err != nil
		if !missing && commit != known {
			b, missing, err = gitdiff.ShowBytes(a.Files, ctx, r, dir, commit, path)
			missing = missing || err != nil
		}
		a.post(func() {
			a.heads.mu.Lock()
			defer a.heads.mu.Unlock()
			e, ok := a.heads.entries[fileKey(wt, path)]
			if !ok {
				return
			}
			e.reading, e.stale = false, false
			if commit == known && e.read && err == nil {
				return
			}
			e.read, e.commit, e.missing, e.text = true, commit, missing, string(b)
		})
	})
}

func (a *App) staleHeads(wt core.ID) {
	a.staleBlames(wt)
	a.heads.mu.Lock()
	defer a.heads.mu.Unlock()
	prefix := string(wt) + "\x00"
	for k, e := range a.heads.entries {
		if len(k) > len(prefix) && k[:len(prefix)] == prefix {
			e.stale = true
		}
	}
}
