package app

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strconv"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

func treeRoot(fsys files.FS, dir string) (files.Root, error) {
	r, err := fsys.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	f, err := files.Fence(r)
	if err != nil {
		r.Close()
		return nil, err
	}
	return f, nil
}

func heldAt(fsys files.FS, roots []wtRoot, p string) (files.Root, string, string, error) {
	p = filepath.Clean(p)
	dir, name := filepath.Dir(p), filepath.Base(p)
	best := -1
	for _, r := range roots {
		if rel, err := filepath.Rel(r.path, p); err == nil && filepath.IsLocal(rel) && len(r.path) > best {
			dir, name, best = r.path, rel, len(r.path)
		}
	}
	r, err := treeRoot(fsys, dir)
	if err != nil {
		return nil, "", "", err
	}
	return r, dir, name, nil
}

type RootTrasher interface {
	TrashIn(r files.Root, dir, name string) (string, error)
}

func trashHeld(tr Trasher, r files.Root, dir, name string) (string, error) {
	if t, ok := tr.(RootTrasher); ok {
		return t.TrashIn(r, dir, name)
	}
	if _, err := r.Lstat(name); err != nil {
		return "", err
	}
	return tr.Trash(filepath.Join(dir, name))
}

func (t placeTrash) TrashIn(r files.Root, dir, name string) (string, error) {
	if _, ok := t.runnerOf(dir); !ok {
		return trashHeld(t.mac, r, dir, name)
	}
	if err := heldRemote(r, "trash", name); err != nil {
		return "", err
	}
	return t.Trash(filepath.Join(dir, name))
}

func (t placeTrash) RestoreIn(trashed string, r files.Root, dir, name string) error {
	if _, err := r.Lstat(name); !errors.Is(err, fs.ErrNotExist) {
		if err == nil {
			return errors.New("Its name is taken again there.")
		}
		return err
	}
	if d := filepath.Dir(name); d != "." {
		if err := r.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	if _, ok := t.runnerOf(trashed); ok {
		if err := heldRemote(r, "restore", name); err != nil {
			return err
		}
		return t.Restore(trashed, filepath.Join(dir, name))
	}
	return files.MoveIn(trashed, r, name)
}

func heldRemote(r files.Root, op, name string) error {
	if f, ok := r.(remEnvFenced); ok {
		return f.held(op, name, lastAny)
	}
	_, err := r.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func (t tempTrash) TrashIn(r files.Root, _, name string) (string, error) {
	return moveOutTo(t.fsys, r, name, filepath.Join(t.fsys.TempDir(), "bento-trash"))
}

func (r rootTrash) TrashIn(root files.Root, _, name string) (string, error) {
	return moveOutTo(r.fsys, root, name, r.dir)
}

func moveOutTo(fsys files.FS, r files.Root, name, dir string) (string, error) {
	if _, err := r.Lstat(name); err != nil {
		return "", err
	}
	dir = filepath.Join(dir, strconv.FormatInt(time.Now().UnixNano(), 36))
	if err := fsys.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	to := filepath.Join(dir, filepath.Base(name))
	return to, files.MoveOut(r, name, to)
}
