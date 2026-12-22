package app

import (
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (a *App) scratchPathWhy(p string) string {
	if a.ScratchDir == "" {
		return "Bento has no scratch folder."
	}
	name := filepath.Base(p)
	if !filepath.IsAbs(p) || filepath.Clean(p) != p || filepath.Dir(p) != filepath.Clean(a.ScratchDir) || strings.HasPrefix(name, ".") {
		return p + " is not a scratch file of Bento's."
	}
	return ""
}

func withoutScratch(p string) func([]string) []string {
	return func(l []string) []string { return slices.DeleteFunc(l, func(s string) bool { return s == p }) }
}

func (a *App) deleteScratch(ev core.ScratchDeleteRequested) {
	name := filepath.Base(ev.Path)
	couldNot := "Could not move " + name + " to the Trash"
	if why := a.scratchPathWhy(ev.Path); why != "" {
		a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: couldNot, Body: why}})
		return
	}
	a.editScratches(false, withoutScratch(ev.Path))
	tr := a.macTrasher()
	a.background(func() {
		a.waitForScratchSaves(ev.Path, renameSaveWait)
		var to string
		info, err := a.Files.Lstat(ev.Path)
		gone := errors.Is(err, fs.ErrNotExist)
		if err == nil && info.IsDir() {
			err = errors.New("It is a folder, not a scratch file.")
		}
		if err == nil {
			to, err = tr.Trash(ev.Path)
		}
		a.post(func() {
			now := a.now()
			switch {
			case gone:
				a.apply(now, core.ScratchDeleted{Path: ev.Path})
			case err != nil:
				a.editScratches(true, func(l []string) []string { return l })
				a.apply(now, core.AddNotice{Notice: core.Notice{Title: couldNot, Body: errWords(pathless(err))}})
			default:
				a.editScratches(false, withoutScratch(ev.Path))
				a.apply(now, core.ScratchDeleted{Path: ev.Path, Trashed: to})
			}
		})
	})
}

func (a *App) restoreScratch(ev core.ScratchRestoreRequested) {
	name := filepath.Base(ev.Path)
	if why := a.scratchPathWhy(ev.Path); why != "" {
		a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "Undo delete failed", Body: why}})
		return
	}
	a.background(func() {
		var err error
		if _, lerr := a.Files.Lstat(ev.Path); lerr == nil {
			err = errors.New(name + " already exists, so it stays in the Trash.")
		} else if merr := a.Files.MkdirAll(filepath.Dir(ev.Path), 0o755); merr != nil {
			err = errors.New("Could not restore " + name + " from the Trash. " + errWords(pathless(merr)))
		} else if rerr := a.Files.Rename(ev.Trashed, ev.Path); rerr != nil {
			err = errors.New("Could not restore " + name + " from the Trash. " + errWords(pathless(rerr)))
		}
		a.post(func() {
			now := a.now()
			if err != nil {
				a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Undo delete failed", Body: errSentence(err)}})
				return
			}
			a.editScratches(true, func(l []string) []string { return append([]string{ev.Path}, withoutScratch(ev.Path)(l)...) })
			a.apply(now, core.ScratchRestored{Path: ev.Path, Reopen: ev.Reopen})
		})
	})
}

func (a *App) waitForScratchSaves(p string, limit time.Duration) {
	for end := a.now().Add(limit); a.now().Before(end); time.Sleep(20 * time.Millisecond) {
		if !a.savingScratch(p) {
			return
		}
	}
}

func (a *App) savingScratch(p string) bool {
	a.editor.mu.Lock()
	defer a.editor.mu.Unlock()
	for key, f := range a.editor.entries {
		if _, fp, _ := strings.Cut(key, "\x00"); f.saving && fp == p {
			return true
		}
	}
	return false
}
