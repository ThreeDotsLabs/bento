package files

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

var ErrFenced = errors.New("bento doesn't follow a link or reach a git folder here")

type Fencer interface {
	Fenced(deny ...string) (Root, error)
}

func Fence(r Root, deny ...string) (Root, error) {
	if f, ok := r.(Fencer); ok {
		return f.Fenced(deny...)
	}
	return r, nil
}

func IsGitName(name string) bool { return strings.EqualFold(name, ".git") }

type id struct{ dev, ino uint64 }

func idOf(st *unix.Stat_t) id { return id{uint64(st.Dev), uint64(st.Ino)} }

type fencedRoot struct {
	inner Root
	fd    int
	path  string
	deny  map[id]string
}

func (r osRoot) Fenced(deny ...string) (Root, error) {
	fd, err := unix.Open(r.Name(), unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: r.Name(), Err: err}
	}
	f := &fencedRoot{inner: r, fd: fd, path: r.Name(), deny: map[id]string{}}
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		f.Close()
		return nil, &fs.PathError{Op: "stat", Path: r.Name(), Err: err}
	}
	at, err := r.Root.Stat(".")
	if err != nil {
		f.Close()
		return nil, err
	}
	if s, ok := at.Sys().(*syscall.Stat_t); !ok || uint64(s.Dev) != uint64(st.Dev) || uint64(s.Ino) != uint64(st.Ino) {
		f.Close()
		return nil, fmt.Errorf("%s changed while bento opened it: %w", r.Name(), ErrFenced)
	}
	for _, d := range deny {
		var ds unix.Stat_t
		if unix.Stat(d, &ds) == nil {
			f.deny[idOf(&ds)] = d
		}
	}
	if err := f.held(fd, r.Name()); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func (r *fencedRoot) held(fd int, path string) error {
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return &fs.PathError{Op: "stat", Path: path, Err: err}
	}
	if d, ok := r.deny[idOf(&st)]; ok {
		return &fs.PathError{Op: "open", Path: path, Err: fmt.Errorf("it is %s: %w", d, ErrFenced)}
	}
	return nil
}

func (r *fencedRoot) parent(op, name string, create bool, perm fs.FileMode) (int, string, error) {
	if !filepath.IsLocal(name) {
		return -1, "", &fs.PathError{Op: op, Path: name, Err: errors.New("path escapes from parent")}
	}
	name = filepath.Clean(name)
	parts := strings.Split(name, string(filepath.Separator))
	for _, p := range parts {
		if IsGitName(p) {
			return -1, "", &fs.PathError{Op: op, Path: filepath.Join(r.path, name), Err: ErrFenced}
		}
	}
	fd := r.fd
	at := r.path
	for _, p := range parts[:len(parts)-1] {
		at = filepath.Join(at, p)
		next, err := unix.Openat(fd, p, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		if errors.Is(err, unix.ENOENT) && create {
			if err = unix.Mkdirat(fd, p, uint32(perm.Perm())); err == nil || errors.Is(err, unix.EEXIST) {
				next, err = unix.Openat(fd, p, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
			}
		}
		if fd != r.fd {
			_ = unix.Close(fd)
		}
		switch {
		case errors.Is(err, unix.ELOOP), errors.Is(err, unix.ENOTDIR):
			return -1, "", &fs.PathError{Op: op, Path: at, Err: fmt.Errorf("a link or a file in a folder's place: %w", ErrFenced)}
		case err != nil:
			return -1, "", &fs.PathError{Op: op, Path: at, Err: err}
		}
		if err := r.held(next, at); err != nil {
			_ = unix.Close(next)
			return -1, "", err
		}
		fd = next
	}
	last := parts[len(parts)-1]
	var st unix.Stat_t
	if unix.Fstatat(fd, last, &st, unix.AT_SYMLINK_NOFOLLOW) == nil {
		if d, ok := r.deny[idOf(&st)]; ok {
			r.closeParent(fd)
			return -1, "", &fs.PathError{Op: op, Path: filepath.Join(r.path, name), Err: fmt.Errorf("it is %s: %w", d, ErrFenced)}
		}
	}
	return fd, last, nil
}

func (r *fencedRoot) closeParent(fd int) {
	if fd != r.fd && fd >= 0 {
		_ = unix.Close(fd)
	}
}

func (r *fencedRoot) Open(name string) (File, error) {
	return r.OpenFile(name, os.O_RDONLY, 0)
}

var ErrHardLinked = errors.New("the file has another name (a hard link) bento won't write through")

func (r *fencedRoot) OpenFile(name string, flag int, perm fs.FileMode) (File, error) {
	full := filepath.Join(r.path, name)
	if name == "." {
		return nil, &fs.PathError{Op: "open", Path: full, Err: fmt.Errorf("a folder: %w", ErrFenced)}
	}
	dir, last, err := r.parent("open", name, false, 0)
	if err != nil {
		return nil, err
	}
	defer r.closeParent(dir)
	write := flag&(os.O_WRONLY|os.O_RDWR) != 0
	trunc := write && flag&os.O_TRUNC != 0
	if trunc {
		flag &^= os.O_TRUNC
	}
	fd, err := unix.Openat(dir, last, flag|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, uint32(perm.Perm()))
	switch {
	case errors.Is(err, unix.ELOOP):
		return nil, &fs.PathError{Op: "open", Path: full, Err: fmt.Errorf("a link: %w", ErrFenced)}
	case err != nil:
		return nil, &fs.PathError{Op: "open", Path: full, Err: err}
	}
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		_ = unix.Close(fd)
		return nil, &fs.PathError{Op: "stat", Path: full, Err: err}
	}
	if uint32(st.Mode)&unix.S_IFMT != unix.S_IFREG {
		_ = unix.Close(fd)
		return nil, &fs.PathError{Op: "open", Path: full, Err: fmt.Errorf("not a plain file: %w", ErrFenced)}
	}
	if write && st.Nlink > 1 {
		_ = unix.Close(fd)
		return nil, &fs.PathError{Op: "open", Path: full, Err: fmt.Errorf("%w: %w", ErrHardLinked, ErrFenced)}
	}
	if trunc {
		if err := unix.Ftruncate(fd, 0); err != nil {
			_ = unix.Close(fd)
			return nil, &fs.PathError{Op: "truncate", Path: full, Err: err}
		}
	}
	_ = unix.SetNonblock(fd, false)
	return os.NewFile(uintptr(fd), full), nil
}

func (r *fencedRoot) Lstat(name string) (fs.FileInfo, error) {
	full := filepath.Join(r.path, name)
	if name == "." {
		var st unix.Stat_t
		if err := unix.Fstat(r.fd, &st); err != nil {
			return nil, &fs.PathError{Op: "lstat", Path: full, Err: err}
		}
		return statInfo{name: filepath.Base(r.path), st: st}, nil
	}
	dir, last, err := r.parent("lstat", name, false, 0)
	if err != nil {
		return nil, err
	}
	defer r.closeParent(dir)
	var st unix.Stat_t
	if err := unix.Fstatat(dir, last, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return nil, &fs.PathError{Op: "lstat", Path: full, Err: err}
	}
	return statInfo{name: last, st: st}, nil
}

func (r *fencedRoot) MkdirAll(name string, perm fs.FileMode) error {
	if filepath.Clean(name) == "." {
		return nil
	}
	dir, last, err := r.parent("mkdir", name, true, perm)
	if err != nil {
		return err
	}
	defer r.closeParent(dir)
	if err := unix.Mkdirat(dir, last, uint32(perm.Perm())); err != nil && !errors.Is(err, unix.EEXIST) {
		return &fs.PathError{Op: "mkdir", Path: filepath.Join(r.path, name), Err: err}
	}
	next, err := unix.Openat(dir, last, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return &fs.PathError{Op: "mkdir", Path: filepath.Join(r.path, name), Err: fmt.Errorf("%v: %w", err, ErrFenced)}
	}
	defer unix.Close(next)
	return r.held(next, filepath.Join(r.path, name))
}

func (r *fencedRoot) Symlink(target, link string) error {
	dir, last, err := r.parent("symlink", link, false, 0)
	if err != nil {
		return err
	}
	defer r.closeParent(dir)
	if err := unix.Symlinkat(target, dir, last); err != nil {
		return &fs.PathError{Op: "symlink", Path: filepath.Join(r.path, link), Err: err}
	}
	return nil
}

func (r *fencedRoot) Rename(from, to string) error {
	fdir, flast, err := r.parent("rename", from, false, 0)
	if err != nil {
		return err
	}
	defer r.closeParent(fdir)
	tdir, tlast, err := r.parent("rename", to, false, 0)
	if err != nil {
		return err
	}
	defer r.closeParent(tdir)
	if err := unix.Renameat(fdir, flast, tdir, tlast); err != nil {
		return &os.LinkError{Op: "rename", Old: filepath.Join(r.path, from), New: filepath.Join(r.path, to), Err: err}
	}
	return nil
}

func (r *fencedRoot) Remove(name string) error {
	dir, last, err := r.parent("remove", name, false, 0)
	if err != nil {
		return err
	}
	defer r.closeParent(dir)
	err = unix.Unlinkat(dir, last, 0)
	if err == nil {
		return nil
	}
	if e := unix.Unlinkat(dir, last, unix.AT_REMOVEDIR); e == nil {
		return nil
	} else if !errors.Is(e, unix.ENOTDIR) {
		err = e
	}
	return &fs.PathError{Op: "remove", Path: filepath.Join(r.path, name), Err: err}
}

func (r *fencedRoot) FS() fs.FS { return r.inner.FS() }

func (r *fencedRoot) Close() error {
	_ = unix.Close(r.fd)
	return r.inner.Close()
}

type statInfo struct {
	name string
	st   unix.Stat_t
}

func (s statInfo) Name() string       { return s.name }
func (s statInfo) Size() int64        { return s.st.Size }
func (s statInfo) ModTime() time.Time { return time.Unix(s.st.Mtim.Unix()) }
func (s statInfo) IsDir() bool        { return s.Mode().IsDir() }
func (s statInfo) Sys() any           { return &s.st }

func (s statInfo) FileID() string {
	return strconv.FormatUint(uint64(s.st.Dev), 10) + ":" + strconv.FormatUint(uint64(s.st.Ino), 10)
}
func (s statInfo) Mode() fs.FileMode {
	mode := uint32(s.st.Mode)
	m := fs.FileMode(mode & 0o777)
	switch mode & unix.S_IFMT {
	case unix.S_IFDIR:
		m |= fs.ModeDir
	case unix.S_IFLNK:
		m |= fs.ModeSymlink
	case unix.S_IFIFO:
		m |= fs.ModeNamedPipe
	case unix.S_IFSOCK:
		m |= fs.ModeSocket
	case unix.S_IFCHR:
		m |= fs.ModeDevice | fs.ModeCharDevice
	case unix.S_IFBLK:
		m |= fs.ModeDevice
	}
	if mode&unix.S_ISUID != 0 {
		m |= fs.ModeSetuid
	}
	if mode&unix.S_ISGID != 0 {
		m |= fs.ModeSetgid
	}
	if mode&unix.S_ISVTX != 0 {
		m |= fs.ModeSticky
	}
	return m
}
