package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

func (a *App) undoPaste(ev core.UndoPasteRequested) {
	_, wt, ok := a.worktreeOf(ev.WorktreeID)
	if !ok {
		return
	}
	root := expandHome(a.Files, wt.Path)
	roots := a.worktreeRoots()
	tr := a.trasher()
	a.background(func() {
		var back []core.PastedFile
		var stuck []string
		files := slices.Clone(ev.Files)
		slices.Reverse(files)
		for _, f := range files {
			at := filepath.Join(root, filepath.FromSlash(f.To))
			if ev.Op == core.PasteOpCopy || ev.Op == core.PasteOpDuplicate {
				if _, err := tr.Trash(at); err != nil {
					stuck = append(stuck, fmt.Sprintf("%s: %v", f.To, err))
					continue
				}
				back = append(back, f)
				continue
			}
			home := f.From
			if f.FromWorktree != "" {
				home = filepath.Join(rootOf(roots, f.FromWorktree), filepath.FromSlash(f.From))
			}
			if taken, err := a.Files.Lstat(home); !errors.Is(err, fs.ErrNotExist) && !sameFile(a.Files, taken, at) {
				stuck = append(stuck, fmt.Sprintf("%s stays in %s: the name is taken again", path.Base(f.To), placeOf(f.To)))
				continue
			}
			a.waitForSaves(ev.WorktreeID, f.To, renameSaveWait)
			if err := a.Files.MkdirAll(filepath.Dir(home), 0o755); err != nil {
				stuck = append(stuck, fmt.Sprintf("%s: %v", f.To, err))
				continue
			}
			if err := movePasted(a.Files, at, home, tr); err != nil {
				stuck = append(stuck, fmt.Sprintf("%s: %v", f.To, err))
				continue
			}
			if f.FromWorktree == ev.WorktreeID {
				_ = gitdiff.MoveTracked(context.Background(), a.gitAt(root), f.To, f.From)
			}
			back = append(back, f)
		}
		a.post(func() {
			a.apply(a.now(), core.PasteUndone{WorktreeID: ev.WorktreeID, Op: ev.Op, Back: back, Stuck: stuck})
			a.refreshAfterPaste(ev.WorktreeID, back)
		})
	})
}

func rootOf(roots []wtRoot, id core.ID) string {
	for _, r := range roots {
		if r.id == id {
			return r.path
		}
	}
	return ""
}

func placeOf(p string) string {
	if d := path.Dir(p); d != "." {
		return d
	}
	return "the worktree's root"
}

func sameFile(fsys files.FS, info fs.FileInfo, p string) bool {
	if info == nil {
		return false
	}
	other, err := fsys.Lstat(p)
	return err == nil && os.SameFile(info, other)
}
