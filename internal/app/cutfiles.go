package app

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type FilesPasteboard interface {
	SetFiles(paths []string, text string) int
	ChangeCount() int
}

type ClipboardMissing interface {
	Missing() string
}

type CopyFailed interface {
	CopyFailed() string
}

func (a *App) copyFailed(pb any) bool {
	f, ok := pb.(CopyFailed)
	if !ok {
		return false
	}
	why := f.CopyFailed()
	if why == "" {
		return false
	}
	a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: why}})
	return true
}

func (a *App) copyMissing(pb any) bool {
	m, ok := pb.(ClipboardMissing)
	if !ok {
		return false
	}
	why := m.Missing()
	if why == "" {
		return false
	}
	a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: why}})
	return true
}

const cutCheckEvery = time.Second

func (a *App) copyTreeFiles(ev core.CopyTreeFilesRequested) {
	_, wt, ok := a.worktreeOf(ev.WorktreeID)
	pb := a.Sandbox.Pasteboard
	if !ok || pb == nil {
		return
	}
	if a.copyMissing(pb) {
		return
	}
	root := expandHome(a.Files, wt.Path)
	abs := make([]string, len(ev.Paths))
	for i, p := range ev.Paths {
		abs[i] = filepath.Join(root, filepath.FromSlash(p))
	}
	text := strings.Join(abs, "\n")
	a.background(func() {
		count := 0
		if fp, ok := pb.(FilesPasteboard); ok {
			count = fp.SetFiles(abs, text)
		} else {
			pb.SetText(text)
		}
		a.post(func() {
			if a.copyFailed(pb) {
				return
			}
			a.apply(a.now(), core.TreeFilesCopied{WorktreeID: ev.WorktreeID, Paths: ev.Paths, Cut: ev.Cut, Count: count})
		})
	})
}

func (a *App) cutSources() ([]string, bool) {
	c := a.State.Cut
	if c == nil {
		return nil, false
	}
	fp, ok := a.Sandbox.Pasteboard.(FilesPasteboard)
	if !ok || fp.ChangeCount() != c.Count {
		return nil, false
	}
	_, wt, ok := a.worktreeOf(c.WorktreeID)
	if !ok {
		return nil, false
	}
	root := expandHome(a.Files, wt.Path)
	out := make([]string, len(c.Paths))
	for i, p := range c.Paths {
		out[i] = filepath.Join(root, filepath.FromSlash(p))
	}
	return out, true
}

func (a *App) tickCut(now time.Time) {
	if a.State.Cut == nil || now.Before(a.cutChecked.Add(cutCheckEvery)) {
		return
	}
	a.cutChecked = now
	if fp, ok := a.Sandbox.Pasteboard.(FilesPasteboard); ok && fp.ChangeCount() != a.State.Cut.Count {
		a.apply(now, core.EndCut{})
	}
}
