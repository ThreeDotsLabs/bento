package app

import (
	"os"
	"path/filepath"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

func (f remEnvFenced) MoveOut(name, to string) error {
	if err := f.held("rename", name, lastAny); err != nil {
		return err
	}
	return f.r.Rename(filepath.Join(f.dir, name), to)
}

func (f remEnvFenced) MoveIn(from, name string) error {
	if err := f.held("rename", name, lastAny); err != nil {
		return err
	}
	return f.r.Rename(from, filepath.Join(f.dir, name))
}

func (f remEnvFenced) RenameTo(name string, to files.Root, toName string) error {
	t, ok := to.(remEnvFenced)
	if !ok || t.r != f.r {
		return &os.LinkError{Op: "rename", Old: name, New: toName, Err: files.ErrFenced}
	}
	if err := f.held("rename", name, lastAny); err != nil {
		return err
	}
	if err := t.held("rename", toName, lastAny); err != nil {
		return err
	}
	return f.r.Rename(filepath.Join(f.dir, name), filepath.Join(t.dir, toName))
}
