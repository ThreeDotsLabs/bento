package files

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sys/unix"
)

func Replace(r Root, name string, data []byte, perm fs.FileMode) error {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return err
	}
	tmp := filepath.Join(filepath.Dir(name), "."+filepath.Base(name)+".bento-"+hex.EncodeToString(b[:]))
	f, err := r.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Chmod(perm)
	}
	if err = errors.Join(err, f.Close()); err == nil {
		err = r.Rename(tmp, name)
	}
	if err != nil {
		_ = r.Remove(tmp)
		return err
	}
	return nil
}

func ReadIn(r Root, name string, max int64) ([]byte, error) {
	f, err := OpenPlain(r, name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return ReadAllMax(f, name, max)
}

type Linker interface {
	Link(oldname, newname string) error
}

func (r *fencedRoot) Link(oldname, newname string) error {
	odir, olast, err := r.parent("link", oldname, false, 0)
	if err != nil {
		return err
	}
	defer r.closeParent(odir)
	ndir, nlast, err := r.parent("link", newname, false, 0)
	if err != nil {
		return err
	}
	defer r.closeParent(ndir)
	if err := unix.Linkat(odir, olast, ndir, nlast, 0); err != nil {
		return &os.LinkError{Op: "link", Old: filepath.Join(r.path, oldname), New: filepath.Join(r.path, newname), Err: err}
	}
	return nil
}

func OpenFenced(fsys FS, dir string) (Root, error) {
	before, err := fsys.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if before.Mode()&fs.ModeSymlink != 0 || !before.IsDir() {
		return nil, &fs.PathError{Op: "open", Path: dir, Err: fmt.Errorf("not a folder: %w", ErrFenced)}
	}
	r, err := fsys.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	f, err := Fence(r)
	if err != nil {
		r.Close()
		return nil, err
	}
	if at, err := f.Lstat("."); err == nil {
		if same, known := SameFile(at, before); known && !same {
			f.Close()
			return nil, &fs.PathError{Op: "open", Path: dir, Err: fmt.Errorf("it changed while bento opened it: %w", ErrFenced)}
		}
	}
	return f, nil
}

func OpenFencedPath(fsys FS, dir string) (Root, error) {
	if !filepath.IsAbs(dir) {
		return nil, &fs.PathError{Op: "open", Path: dir, Err: errors.New("not an absolute path")}
	}
	dir = filepath.Clean(dir)
	var last fs.FileInfo
	at := string(filepath.Separator)
	for _, part := range strings.Split(strings.TrimPrefix(dir, at), string(filepath.Separator)) {
		if part == "" {
			continue
		}
		at = filepath.Join(at, part)
		fi, err := fsys.Lstat(at)
		if err != nil {
			return nil, err
		}
		if fi.Mode()&fs.ModeSymlink != 0 || !fi.IsDir() {
			return nil, &fs.PathError{Op: "open", Path: at, Err: fmt.Errorf("a link or a file on the way: %w", ErrFenced)}
		}
		last = fi
	}
	r, err := OpenFenced(fsys, dir)
	if err != nil {
		return nil, err
	}
	if last != nil {
		held, err := r.Lstat(".")
		if err != nil {
			r.Close()
			return nil, err
		}
		if same, known := SameFile(held, last); known && !same {
			r.Close()
			return nil, &fs.PathError{Op: "open", Path: dir, Err: fmt.Errorf("a folder on its way changed while bento opened it: %w", ErrFenced)}
		}
	}
	return r, nil
}

func OpenFencedBelow(fsys FS, root, dir string, deny ...string) (Root, error) {
	root, dir = filepath.Clean(root), filepath.Clean(dir)
	rel, err := filepath.Rel(root, dir)
	if err != nil || !filepath.IsLocal(rel) {
		return nil, &fs.PathError{Op: "open", Path: dir, Err: fmt.Errorf("not inside %s: %w", root, ErrFenced)}
	}
	top, err := fsys.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	last, err := top.Lstat(".")
	at := ""
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		if err != nil || part == "." {
			break
		}
		at = filepath.Join(at, part)
		last, err = top.Lstat(at)
		if err == nil && (last.Mode()&fs.ModeSymlink != 0 || !last.IsDir()) {
			err = &fs.PathError{Op: "open", Path: filepath.Join(root, at), Err: fmt.Errorf("a link or a file on the way: %w", ErrFenced)}
		}
	}
	top.Close()
	if err != nil {
		return nil, err
	}
	real := root
	if r, err := fsys.EvalSymlinks(root); err == nil {
		real = r
	}
	r, err := fsys.OpenRoot(filepath.Join(real, rel))
	if err != nil {
		return nil, err
	}
	f, err := Fence(r, deny...)
	if err != nil {
		r.Close()
		return nil, err
	}
	held, err := f.Lstat(".")
	if err != nil {
		f.Close()
		return nil, err
	}
	if same, known := SameFile(held, last); known && !same {
		f.Close()
		return nil, &fs.PathError{Op: "open", Path: dir, Err: fmt.Errorf("a folder on its way changed while bento opened it: %w", ErrFenced)}
	}
	return f, nil
}

type Lister interface {
	ReadDir(name string) ([]fs.DirEntry, error)
}

func ReadDirIn(r Root, name string) ([]fs.DirEntry, error) {
	if l, ok := r.(Lister); ok {
		return l.ReadDir(name)
	}
	return fs.ReadDir(r.FS(), filepath.ToSlash(name))
}

func (r *fencedRoot) ReadDir(name string) ([]fs.DirEntry, error) {
	full := filepath.Join(r.path, name)
	var fd int
	if filepath.Clean(name) == "." {
		d, err := unix.Openat(r.fd, ".", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
		if err != nil {
			return nil, &fs.PathError{Op: "readdir", Path: full, Err: err}
		}
		fd = d
	} else {
		dir, last, err := r.parent("readdir", name, false, 0)
		if err != nil {
			return nil, err
		}
		d, err := unix.Openat(dir, last, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		r.closeParent(dir)
		switch {
		case errors.Is(err, unix.ELOOP), errors.Is(err, unix.ENOTDIR):
			return nil, &fs.PathError{Op: "readdir", Path: full, Err: fmt.Errorf("a link or a file in a folder's place: %w", ErrFenced)}
		case err != nil:
			return nil, &fs.PathError{Op: "readdir", Path: full, Err: err}
		}
		if err := r.held(d, full); err != nil {
			_ = unix.Close(d)
			return nil, err
		}
		fd = d
	}
	f := os.NewFile(uintptr(fd), full)
	defer f.Close()
	entries, err := f.ReadDir(-1)
	slices.SortFunc(entries, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return entries, err
}

func RenameInto(fsys FS, from string, to Root, dir, name string) error {
	if !filepath.IsLocal(name) || filepath.Base(name) != name {
		return &fs.PathError{Op: "rename", Path: name, Err: errors.New("not a name in the folder")}
	}
	if fr, ok := to.(*fencedRoot); ok {
		pfd, err := unix.Open(filepath.Dir(from), unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
		if err != nil {
			return &fs.PathError{Op: "open", Path: filepath.Dir(from), Err: err}
		}
		defer unix.Close(pfd)
		if err := unix.Renameat(pfd, filepath.Base(from), fr.fd, name); err != nil {
			return &os.LinkError{Op: "rename", Old: from, New: filepath.Join(fr.path, name), Err: err}
		}
		return nil
	}
	return fsys.Rename(from, filepath.Join(dir, name))
}
