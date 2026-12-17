package files

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"golang.org/x/sys/unix"
)

type linkReader interface {
	Readlink(name string) (string, error)
}

type chmodder interface {
	Chmod(name string, mode fs.FileMode) error
}

func ChmodIn(r Root, name string, mode fs.FileMode) error {
	if c, ok := r.(chmodder); ok {
		return c.Chmod(name, mode)
	}
	return &fs.PathError{Op: "chmod", Path: name, Err: errors.ErrUnsupported}
}

func ReadlinkIn(r Root, name string) (string, error) {
	if l, ok := r.(linkReader); ok {
		return l.Readlink(name)
	}
	return "", &fs.PathError{Op: "readlink", Path: name, Err: errors.ErrUnsupported}
}

func RemoveAllIn(r Root, name string) error {
	info, err := r.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.IsDir() {
		if c, ok := r.(chmodder); ok && info.Mode().Perm()&0o700 != 0o700 {
			_ = c.Chmod(name, 0o700|info.Mode().Perm())
		}
		entries, err := ReadDirIn(r, name)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if err := RemoveAllIn(r, filepath.Join(name, e.Name())); err != nil {
				return err
			}
		}
	}
	if err := r.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func (r *fencedRoot) Readlink(name string) (string, error) {
	dir, last, err := r.parent("readlink", name, false, 0)
	if err != nil {
		return "", err
	}
	defer r.closeParent(dir)
	buf := make([]byte, 4096)
	n, err := unix.Readlinkat(dir, last, buf)
	if err != nil {
		return "", &fs.PathError{Op: "readlink", Path: filepath.Join(r.path, name), Err: err}
	}
	return string(buf[:n]), nil
}

func (r *fencedRoot) Chmod(name string, mode fs.FileMode) error {
	full := filepath.Join(r.path, name)
	var fd int
	var err error
	if filepath.Clean(name) == "." {
		fd, err = unix.Openat(r.fd, ".", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	} else {
		dir, last, perr := r.parent("chmod", name, false, 0)
		if perr != nil {
			return perr
		}
		var st unix.Stat_t
		if err := unix.Fstatat(dir, last, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
			r.closeParent(dir)
			return &fs.PathError{Op: "chmod", Path: full, Err: err}
		}
		if k := uint32(st.Mode) & unix.S_IFMT; k != unix.S_IFDIR && k != unix.S_IFREG {
			r.closeParent(dir)
			return &fs.PathError{Op: "chmod", Path: full, Err: fmt.Errorf("neither a folder nor a plain file: %w", ErrFenced)}
		}
		fd, err = unix.Openat(dir, last, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
		r.closeParent(dir)
	}
	switch {
	case errors.Is(err, unix.ELOOP):
		return &fs.PathError{Op: "chmod", Path: full, Err: fmt.Errorf("a link: %w", ErrFenced)}
	case err != nil:
		return &fs.PathError{Op: "chmod", Path: full, Err: err}
	}
	defer unix.Close(fd)
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return &fs.PathError{Op: "chmod", Path: full, Err: err}
	}
	switch k := uint32(st.Mode) & unix.S_IFMT; {
	case k != unix.S_IFDIR && k != unix.S_IFREG:
		return &fs.PathError{Op: "chmod", Path: full, Err: fmt.Errorf("neither a folder nor a plain file: %w", ErrFenced)}
	case k == unix.S_IFREG && st.Nlink > 1:
		return &fs.PathError{Op: "chmod", Path: full, Err: fmt.Errorf("%w: %w", ErrHardLinked, ErrFenced)}
	}
	if err := unix.Fchmod(fd, uint32(mode.Perm())); err != nil {
		return &fs.PathError{Op: "chmod", Path: full, Err: err}
	}
	return nil
}

func (r fencedMem) ReadDir(name string) ([]fs.DirEntry, error) {
	if filepath.Clean(name) == "." {
		return r.m.ReadDir(r.dir)
	}
	p, err := r.check("readdir", name, false)
	if err != nil {
		return nil, err
	}
	if info, err := r.m.Lstat(p); err == nil && info.Mode()&fs.ModeSymlink != 0 {
		return nil, &fs.PathError{Op: "readdir", Path: p, Err: fmt.Errorf("a link: %w", ErrFenced)}
	}
	return r.m.ReadDir(p)
}

func (r fencedMem) Readlink(name string) (string, error) {
	p, err := r.check("readlink", name, false)
	if err != nil {
		return "", err
	}
	return r.m.Readlink(p)
}

func (r fencedMem) Chmod(name string, mode fs.FileMode) error {
	p, err := r.check("chmod", name, false)
	if err != nil {
		return err
	}
	if info, err := r.m.Lstat(p); err == nil && info.Mode()&fs.ModeSymlink != 0 {
		return &fs.PathError{Op: "chmod", Path: p, Err: fmt.Errorf("a link: %w", ErrFenced)}
	}
	return r.m.Chmod(p, mode)
}

func (r memRoot) Readlink(name string) (string, error) {
	p, err := r.at("readlinkat", name, false)
	if err != nil {
		return "", err
	}
	return r.m.Readlink(p)
}
