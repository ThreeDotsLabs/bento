package spacefile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

const maxSpaceFile = 4 << 20

func OpenCheckout(fsys files.FS, root string) (files.Root, error) {
	r, err := fsys.OpenRoot(root)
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

func openFor(fsys files.FS, root, path string, mkdir bool) (files.Root, string, error) {
	if root != "" {
		if rel, err := filepath.Rel(root, path); err == nil && filepath.IsLocal(rel) {
			r, err := OpenCheckout(fsys, root)
			if err != nil {
				return nil, "", err
			}
			if dir := filepath.Dir(rel); mkdir && dir != "." {
				if err := r.MkdirAll(dir, 0o755); err != nil {
					r.Close()
					return nil, "", err
				}
			}
			return r, rel, nil
		}
	}
	dir := filepath.Dir(path)
	if mkdir {
		if err := fsys.MkdirAll(dir, 0o755); err != nil {
			return nil, "", err
		}
	}
	r, err := fsys.OpenRoot(dir)
	if err != nil {
		return nil, "", err
	}
	return r, filepath.Base(path), nil
}

func ReadIn(fsys files.FS, root, path string) ([]byte, error) {
	r, name, err := openFor(fsys, root, path, false)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	b, err := files.ReadIn(r, name, maxSpaceFile)
	if err == nil && b == nil {
		b = []byte{}
	}
	return b, err
}

func ExistsIn(fsys files.FS, root, path string) (bool, error) {
	r, name, err := openFor(fsys, root, path, false)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer r.Close()
	_, err = r.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

func ReplaceIn(fsys files.FS, root, path string, b []byte) error {
	r, name, err := openFor(fsys, root, path, true)
	if err != nil {
		return err
	}
	defer r.Close()
	mode := os.FileMode(0o644)
	if st, err := r.Lstat(name); err == nil && st.Mode().IsRegular() {
		mode = st.Mode().Perm()
	}
	return files.Replace(r, name, b, mode)
}

func RemoveIn(fsys files.FS, root, path string) error {
	r, name, err := openFor(fsys, root, path, false)
	if err != nil {
		return err
	}
	defer r.Close()
	return r.Remove(name)
}
