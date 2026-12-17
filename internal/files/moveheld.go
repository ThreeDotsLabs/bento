package files

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

type HeldMover interface {
	MoveOut(name, to string) error
	MoveIn(from, name string) error
}

type HeldRenamer interface {
	RenameTo(name string, to Root, toName string) error
}

type LinkReader interface {
	Readlink(name string) (string, error)
}

var errNotHeld = fmt.Errorf("this folder can't be held for the move: %w", ErrFenced)

func MoveOut(r Root, name, to string) error {
	if m, ok := r.(HeldMover); ok {
		return m.MoveOut(name, to)
	}
	return &fs.PathError{Op: "rename", Path: name, Err: errNotHeld}
}

func MoveIn(from string, r Root, name string) error {
	if m, ok := r.(HeldMover); ok {
		return m.MoveIn(from, name)
	}
	return &fs.PathError{Op: "rename", Path: name, Err: errNotHeld}
}

func RenameBetween(from Root, fromName string, to Root, toName string) error {
	if m, ok := from.(HeldRenamer); ok {
		return m.RenameTo(fromName, to, toName)
	}
	return &os.LinkError{Op: "rename", Old: fromName, New: toName, Err: errNotHeld}
}

func (r *fencedRoot) MoveOut(name, to string) error {
	dir, last, err := r.parent("rename", name, false, 0)
	if err != nil {
		return err
	}
	defer r.closeParent(dir)
	if err := unix.Renameat(dir, last, unix.AT_FDCWD, to); err != nil {
		return &os.LinkError{Op: "rename", Old: filepath.Join(r.path, name), New: to, Err: err}
	}
	return nil
}

func (r *fencedRoot) MoveIn(from, name string) error {
	dir, last, err := r.parent("rename", name, false, 0)
	if err != nil {
		return err
	}
	defer r.closeParent(dir)
	if err := unix.Renameat(unix.AT_FDCWD, from, dir, last); err != nil {
		return &os.LinkError{Op: "rename", Old: from, New: filepath.Join(r.path, name), Err: err}
	}
	return nil
}

func (r *fencedRoot) RenameTo(name string, to Root, toName string) error {
	t, ok := to.(*fencedRoot)
	if !ok {
		return &os.LinkError{Op: "rename", Old: name, New: toName, Err: errNotHeld}
	}
	fdir, flast, err := r.parent("rename", name, false, 0)
	if err != nil {
		return err
	}
	defer r.closeParent(fdir)
	tdir, tlast, err := t.parent("rename", toName, false, 0)
	if err != nil {
		return err
	}
	defer t.closeParent(tdir)
	if err := unix.Renameat(fdir, flast, tdir, tlast); err != nil {
		return &os.LinkError{Op: "rename", Old: filepath.Join(r.path, name), New: filepath.Join(t.path, toName), Err: err}
	}
	return nil
}

func (r fencedMem) MoveOut(name, to string) error {
	p, err := r.check("renameat", name, false)
	if err != nil {
		return err
	}
	return r.m.Rename(p, to)
}

func (r fencedMem) MoveIn(from, name string) error {
	p, err := r.check("renameat", name, false)
	if err != nil {
		return err
	}
	return r.m.Rename(from, p)
}

func (r fencedMem) RenameTo(name string, to Root, toName string) error {
	t, ok := to.(fencedMem)
	if !ok || t.m != r.m {
		return &os.LinkError{Op: "rename", Old: name, New: toName, Err: errNotHeld}
	}
	f, err := r.check("renameat", name, false)
	if err != nil {
		return err
	}
	p, err := t.check("renameat", toName, false)
	if err != nil {
		return err
	}
	return r.m.Rename(f, p)
}
