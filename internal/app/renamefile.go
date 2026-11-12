package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

const renameSaveWait = 5 * time.Second

func (a *App) renameFile(ev core.FileRenameRequested) {
	_, wt, ok := a.worktreeOf(ev.WorktreeID)
	if !ok {
		return
	}
	root := expandHome(a.Files, wt.Path)
	from := filepath.Join(root, filepath.FromSlash(ev.From))
	to := filepath.Join(root, filepath.FromSlash(ev.To))
	a.background(func() {
		a.waitForSaves(ev.WorktreeID, ev.From, renameSaveWait)
		err := renameNoClobber(a.Files, from, to)
		var gitErr error
		if err == nil {
			gitErr = gitdiff.MoveTracked(context.Background(), a.gitAt(root), ev.From, ev.To)
		}
		a.post(func() {
			if err != nil {
				a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "Rename failed", Body: err.Error()}})
				return
			}
			if gitErr != nil {
				a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "Renamed, but git was not told", Body: gitErr.Error()}})
			}
			a.apply(a.now(), core.FileRenamed{WorktreeID: ev.WorktreeID, From: ev.From, To: ev.To})
			a.renameEmptyDirs(wt.ID, ev.From, ev.To)
			a.refreshFileList(wt.ID)
			a.refreshChanges(wt.ID)
		})
	})
}

func (a *App) waitForSaves(wt core.ID, p string, limit time.Duration) {
	for end := a.now().Add(limit); a.now().Before(end); time.Sleep(20 * time.Millisecond) {
		if !a.saving(wt, p) {
			return
		}
	}
}

func (a *App) saving(wt core.ID, p string) bool {
	a.editor.mu.Lock()
	defer a.editor.mu.Unlock()
	for key, f := range a.editor.entries {
		id, fp, _ := strings.Cut(key, "\x00")
		if f.saving && core.ID(id) == wt && (fp == p || strings.HasPrefix(fp, p+"/")) {
			return true
		}
	}
	return false
}

func renameNoClobber(fsys files.FS, from, to string) error {
	src, err := fsys.Lstat(from)
	if err != nil {
		return err
	}
	dst, err := fsys.Lstat(to)
	switch {
	case err == nil && !os.SameFile(src, dst):
		return fmt.Errorf("%s already exists", filepath.Base(to))
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return err
	}
	return fsys.Rename(from, to)
}
