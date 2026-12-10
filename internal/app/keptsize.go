package app

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

func (a *App) readKeptSizes() {
	for _, r := range a.State.Removed {
		id := r.Worktree.ID
		trash := r.LeftIn()
		if !r.Gone || trash == "" || r.Missing || r.SizeOf == trash || a.removals.sizing[id] {
			continue
		}
		if a.State.RemovedSizeWhy(r) != "" {
			continue
		}
		if a.removals.sizing == nil {
			a.removals.sizing = map[core.ID]bool{}
		}
		a.removals.sizing[id] = true
		fsys := a.Files
		place := a.State.WorktreePlace(r.Worktree)
		a.background(func() {
			n, why := folderSize(fsys, trash, place.FolderThere(trash))
			a.post(func() {
				delete(a.removals.sizing, id)
				a.apply(a.now(), core.KeptSizeRead{ID: id, Trash: trash, Bytes: n, Why: why})
			})
		})
	}
}

func folderSize(fsys files.FS, dir, there string) (int64, string) {
	var n int64
	var why string
	_ = fsys.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			why = cantRead(dir, there, p, err)
			return fs.SkipAll
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			why = cantRead(dir, there, p, err)
			return fs.SkipAll
		}
		n += info.Size()
		return nil
	})
	return n, why
}

func cantRead(dir, there, p string, err error) string {
	at := there
	if rel, rerr := filepath.Rel(dir, p); rerr == nil && rel != "." {
		at = filepath.Join(there, rel)
	}
	msg := err.Error()
	var pe *fs.PathError
	if errors.As(err, &pe) {
		msg = pe.Err.Error()
	}
	return at + " can't be read: " + strings.TrimSpace(msg)
}
