package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/diffimage"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

type imageCache struct {
	mu      sync.Mutex
	entries map[string]*imageEntry
}

type imageEntry struct {
	version  string
	old, neu diffimage.Picture
	ok       bool
	reading  bool
	failed   *failedRead
}

func (a *App) DiffImages(wt core.ID, pr int, branch bool, list core.BranchList, path, version string) (old, neu diffimage.Picture, ok bool) {
	if a.noGitAt(wt) {
		return
	}
	key := fmt.Sprintf("%s\x00%d\x00%t%s\x00%s", wt, pr, branch, list, path)
	a.images.mu.Lock()
	e := a.images.entry(key)
	if e.ok && e.version == version {
		old, neu := e.old, e.neu
		a.images.mu.Unlock()
		return old, neu, true
	}
	dir, last := a.viewDir(wt, pr), e.failed
	start := !e.reading && !a.stillFailed(last, version, dir)
	if start {
		e.reading = true
	}
	a.images.mu.Unlock()
	if !start {
		return old, neu, false
	}
	read := a.startViewRead(version, dir, last)
	a.background(func() {
		dir, oldRev, newRev, err := a.imageRevs(wt, pr, branch && list != core.BranchUncommitted, list)
		var o, n diffimage.Picture
		if err == nil {
			o, err = a.readPicture(dir, oldRev, path)
		}
		if err == nil {
			n, err = a.readPicture(dir, newRev, path)
		}
		a.post(func() {
			failed := a.viewReadFailed(read, err)
			a.images.mu.Lock()
			defer a.images.mu.Unlock()
			e.reading, e.failed = false, failed
			if err == nil {
				e.version, e.old, e.neu, e.ok = version, o, n, true
			}
		})
	})
	return old, neu, false
}

func (c *imageCache) entry(key string) *imageEntry {
	if c.entries == nil {
		c.entries = map[string]*imageEntry{}
	}
	e, have := c.entries[key]
	if !have {
		if len(c.entries) >= 16 {
			clear(c.entries)
		}
		e = &imageEntry{}
		c.entries[key] = e
	}
	return e
}

func (a *App) FileImage(wt core.ID, path, version string) (pic diffimage.Picture, ok bool) {
	a.images.mu.Lock()
	e := a.images.entry("file\x00" + fileKey(wt, path))
	pic, ok = e.neu, e.ok
	start := !e.reading && !(e.ok && e.version == version)
	if start {
		e.reading = true
	}
	a.images.mu.Unlock()
	if !start {
		return pic, ok
	}
	full, found := a.filePath(wt, path)
	a.background(func() {
		p := diffimage.Picture{Err: "the worktree is gone"}
		if found {
			b, err := files.ReadPlainFile(a.Files, full, maxEditorFile)
			switch {
			case err == nil:
				p = diffimage.Decode(b, false)
			case errors.Is(err, os.ErrNotExist):
				p = diffimage.Picture{Missing: true}
			default:
				p = diffimage.Picture{Err: err.Error()}
			}
		}
		a.post(func() {
			a.images.mu.Lock()
			defer a.images.mu.Unlock()
			e.reading = false
			e.version, e.neu, e.ok = version, p, true
		})
	})
	return pic, ok
}

func (a *App) readPicture(dir, rev, path string) (diffimage.Picture, error) {
	b, missing, err := gitdiff.ShowBytes(a.Files, context.Background(), a.gitAt(dir), dir, rev, path)
	if err != nil {
		return diffimage.Picture{}, err
	}
	return diffimage.Decode(b, missing), nil
}

func (a *App) imageRevs(wt core.ID, pr int, branch bool, list core.BranchList) (dir, oldRev, newRev string, err error) {
	switch {
	case pr > 0:
		sp, _, ok := a.spaceOfWorktree(wt)
		if !ok {
			return "", "", "", fmt.Errorf("no worktree %s", wt)
		}
		a.pulls.mu.Lock()
		e := a.pulls.space(sp.ID).entry(pr)
		base, head := e.base, e.head
		a.pulls.mu.Unlock()
		dir = expandHome(a.Files, sp.Path)
		fork, err := gitdiff.MergeBase(context.Background(), a.gitAt(dir), base, head)
		return dir, fork, head, err
	case branch:
		dir, ok := a.worktreeDir(wt)
		if !ok {
			return "", "", "", fmt.Errorf("no worktree %s", wt)
		}
		a.branches.mu.Lock()
		p := a.branches.get(wt).info.Point
		a.branches.mu.Unlock()
		switch {
		case p.MergeBase == "":
			return dir, "HEAD", "", nil
		case list == core.BranchAll:
			return dir, p.MergeBase, "", nil
		}
		return dir, p.MergeBase, p.Head, nil
	}
	dir, ok := a.worktreeDir(wt)
	if !ok {
		return "", "", "", fmt.Errorf("no worktree %s", wt)
	}
	return dir, "HEAD", "", nil
}
