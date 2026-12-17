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
		r, rerr := treeRoot(a.Files, root)
		if rerr == nil {
			defer r.Close()
		}
		files := slices.Clone(ev.Files)
		slices.Reverse(files)
		for _, f := range files {
			if rerr != nil {
				stuck = append(stuck, fmt.Sprintf("%s: %v", f.To, rerr))
				continue
			}
			at := filepath.FromSlash(f.To)
			if ev.Op == core.PasteOpCopy || ev.Op == core.PasteOpDuplicate {
				if _, err := trashHeld(tr, r, root, at); err != nil {
					stuck = append(stuck, fmt.Sprintf("%s: %v", f.To, err))
					continue
				}
				back = append(back, f)
				continue
			}
			if err := a.movePastedBack(r, root, at, f, roots, tr, ev.WorktreeID); err != nil {
				stuck = append(stuck, err.Error())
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

func (a *App) movePastedBack(r files.Root, root, at string, f core.PastedFile, roots []wtRoot, tr Trasher, wt core.ID) error {
	home := f.From
	if f.FromWorktree != "" {
		home = filepath.Join(rootOf(roots, f.FromWorktree), filepath.FromSlash(f.From))
	} else if err := a.Files.MkdirAll(filepath.Dir(home), 0o755); err != nil {
		return fmt.Errorf("%s: %v", f.To, err)
	}
	hr, _, hname, err := heldAt(a.Files, roots, home)
	if err != nil {
		return fmt.Errorf("%s: %v", f.To, err)
	}
	defer hr.Close()
	taken, err := hr.Lstat(hname)
	switch {
	case err == nil && !sameHeld(r, at, taken):
		return fmt.Errorf("%s stays in %s: the name is taken again", path.Base(f.To), placeOf(f.To))
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("%s: %v", f.To, err)
	}
	a.waitForSaves(wt, f.To, renameSaveWait)
	if d := filepath.Dir(hname); d != "." {
		if err := hr.MkdirAll(d, 0o755); err != nil {
			return fmt.Errorf("%s: %v", f.To, err)
		}
	}
	if err := movePasted(a.Files, r, root, at, hr, hname, tr); err != nil {
		return fmt.Errorf("%s: %v", f.To, err)
	}
	return nil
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

func sameHeld(r files.Root, p string, info fs.FileInfo) bool {
	if info == nil {
		return false
	}
	other, err := r.Lstat(p)
	return err == nil && os.SameFile(info, other)
}
