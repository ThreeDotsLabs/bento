package worktree

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

func realTrash(fsys files.FS, trash string) (fs.FileInfo, error) {
	fi, err := fsys.Lstat(trash)
	switch {
	case err != nil:
		return nil, err
	case fi.Mode()&fs.ModeSymlink != 0:
		return nil, fmt.Errorf("bento's trash at %s is a link: bento won't use it", trash)
	case !fi.IsDir():
		return nil, fmt.Errorf("bento's trash at %s is not a folder: bento won't use it", trash)
	}
	return fi, nil
}

func makeTrash(fsys files.FS, trash string) error {
	if _, err := fsys.Lstat(trash); errors.Is(err, fs.ErrNotExist) {
		if err := fsys.Mkdir(trash, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
	}
	_, err := realTrash(fsys, trash)
	return err
}

type rootRemover interface {
	Stat(name string) (fs.FileInfo, error)
	RemoveAll(name string) error
}

type noFollowRemover interface {
	RemoveAllNoFollow(rel string) error
}

func removeFromTrash(fsys files.FS, trash, name string) error {
	before, err := realTrash(fsys, trash)
	if err != nil {
		return err
	}
	return removeIn(fsys, trash, before, name)
}

func removeIn(fsys files.FS, dir string, before fs.FileInfo, name string) error {
	if name == "" || name == "." || name == ".." || filepath.Base(name) != name {
		return fmt.Errorf("%q is not a name in bento's trash", name)
	}
	r, err := fsys.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer r.Close()
	if nf, ok := r.(noFollowRemover); ok {
		return nf.RemoveAllNoFollow(name)
	}
	rr, ok := r.(rootRemover)
	if !ok {
		return fsys.RemoveAll(filepath.Join(dir, name))
	}
	at, err := rr.Stat(".")
	if err != nil {
		return err
	}
	if !os.SameFile(at, before) {
		return fmt.Errorf("bento's trash at %s changed while bento opened it: bento won't use it", dir)
	}
	return rr.RemoveAll(name)
}

func removeUnder(fsys files.FS, dir string, before fs.FileInfo, rel string) error {
	if !filepath.IsLocal(rel) {
		return fmt.Errorf("%q is not inside %s", rel, dir)
	}
	r, err := fsys.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer r.Close()
	if nf, ok := r.(noFollowRemover); ok {
		return nf.RemoveAllNoFollow(rel)
	}
	rr, ok := r.(rootRemover)
	if !ok {
		return fsys.RemoveAll(filepath.Join(dir, rel))
	}
	at, err := rr.Stat(".")
	if err != nil {
		return err
	}
	if !os.SameFile(at, before) {
		return fmt.Errorf("%s changed while bento opened it: bento won't delete in it", dir)
	}
	return rr.RemoveAll(rel)
}
