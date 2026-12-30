package app

import (
	"errors"
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

type Trasher interface {
	Trash(path string) (string, error)
}

type tempTrash struct{ fsys files.FS }

func (t tempTrash) Trash(p string) (string, error) {
	fsys := t.fsys
	dir, err := trashFolder(fsys, filepath.Join(fsys.TempDir(), "bento-trash"))
	if err != nil {
		return "", err
	}
	to := filepath.Join(dir, filepath.Base(p))
	return to, fsys.Rename(p, to)
}

func trashFolder(fsys files.FS, dir string) (string, error) {
	if err := fsys.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return fsys.MkdirTemp(dir, "")
}

func (a *App) trasher() Trasher { return a.placeTrasher() }

func (a *App) macTrasher() Trasher {
	if a.Trash != nil {
		return a.Trash
	}
	return tempTrash{fsys: a.Files}
}

func (a *App) deleteTreeFiles(ev core.TreeDeleteRequested) {
	_, wt, ok := a.worktreeOf(ev.WorktreeID)
	if !ok {
		return
	}
	root := expandHome(a.Files, wt.Path)
	tr := a.trasher()
	a.background(func() {
		for _, p := range ev.Paths {
			a.waitForSaves(ev.WorktreeID, p, renameSaveWait)
		}
		var done []core.TrashedFile
		var failed string
		r, err := treeRoot(a.Files, root)
		if err != nil && len(ev.Paths) > 0 {
			failed = ev.Paths[0]
		}
		for _, p := range ev.Paths {
			if err != nil {
				break
			}
			var to string
			if to, err = trashHeld(tr, r, root, filepath.FromSlash(p)); err != nil {
				failed = p
				break
			}
			done = append(done, core.TrashedFile{Path: p, Trashed: to})
		}
		if r != nil {
			r.Close()
		}
		a.post(func() {
			now := a.now()
			if err != nil {
				a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Could not move " + failed + " to the Trash", Body: errWords(pathless(err))}})
			}
			a.apply(now, core.TreeFilesDeleted{WorktreeID: ev.WorktreeID, Files: done})
			a.refreshFileList(wt.ID)
			a.refreshChanges(wt.ID)
		})
	})
}

func (a *App) restoreDeleted(ev core.RestoreRequested) {
	_, wt, ok := a.worktreeOf(ev.WorktreeID)
	if !ok {
		return
	}
	root := expandHome(a.Files, wt.Path)
	a.background(func() {
		var errs []error
		var back []string
		r, rerr := treeRoot(a.Files, root)
		if rerr == nil {
			defer r.Close()
		}
		tr := a.placeTrasher()
		for _, f := range ev.Files {
			rel := filepath.FromSlash(f.Path)
			if rerr != nil {
				errs = append(errs, errors.New("Could not restore "+f.Path+" from the Trash. "+errWords(pathless(rerr))))
				continue
			}
			if _, err := r.Lstat(rel); err == nil {
				errs = append(errs, errors.New(f.Path+" already exists, so it stays in the Trash."))
				continue
			}
			if err := tr.RestoreIn(f.Trashed, r, root, rel); err != nil {
				errs = append(errs, errors.New("Could not restore "+f.Path+" from the Trash. "+errWords(pathless(err))))
				continue
			}
			back = append(back, f.Path)
		}
		var reopen []string
		for _, p := range ev.Reopen {
			for _, b := range back {
				if p == b || strings.HasPrefix(p, b+"/") {
					reopen = append(reopen, p)
					break
				}
			}
		}
		err := errors.Join(errs...)
		a.post(func() {
			now := a.now()
			if err != nil {
				var lines []string
				for _, e := range errs {
					lines = append(lines, errSentence(e))
				}
				a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Undo delete failed", Body: strings.Join(lines, "\n")}})
			}
			a.apply(now, core.FilesRestored{WorktreeID: ev.WorktreeID, Back: back, Reopen: reopen})
			a.refreshFileList(wt.ID)
			a.refreshChanges(wt.ID)
		})
	})
}
