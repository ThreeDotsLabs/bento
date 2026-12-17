package app

import (
	"path/filepath"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

func makeHooksIn(fsys files.FS, worktree, hp string) error {
	rel, err := filepath.Rel(worktree, hp)
	if err != nil {
		return err
	}
	r, err := fsys.OpenRoot(worktree)
	if err != nil {
		return err
	}
	defer r.Close()
	return r.MkdirAll(rel, 0o755)
}
