package worktree

import (
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

const maxAdminFile = 1 << 20

func readDotGit(fsys files.FS, path string) ([]byte, error) {
	r, err := fsys.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return files.ReadIn(r, ".git", maxAdminFile)
}

func lstatDotGit(fsys files.FS, path string) (fs.FileInfo, error) {
	r, err := fsys.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return r.Lstat(".git")
}

func writeDotGit(fsys files.FS, path string, data []byte) error {
	r, err := fsys.OpenRoot(path)
	if err != nil {
		return err
	}
	defer r.Close()
	return files.Replace(r, ".git", data, 0o644)
}

func readAdmin(fsys files.FS, admin, name string) ([]byte, error) {
	r, err := files.OpenFenced(fsys, admin)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return files.ReadIn(r, name, maxAdminFile)
}

func lstatAdmin(fsys files.FS, admin, name string) (fs.FileInfo, error) {
	r, err := files.OpenFenced(fsys, admin)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return r.Lstat(name)
}

func registrationIn(fsys files.FS, admin, kept string) (files.Root, string, error) {
	common := filepath.Dir(filepath.Dir(kept))
	worktrees := filepath.Join(common, "worktrees")
	if !samePlace(fsys, filepath.Dir(admin), worktrees) {
		return nil, "", fmt.Errorf("its .git file names %s, not a registration of the repository at %s", admin, common)
	}
	r, err := files.OpenFenced(fsys, worktrees)
	if err != nil {
		return nil, "", err
	}
	return r, filepath.Base(admin), nil
}
