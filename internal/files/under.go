package files

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

var ErrLeadsOut = errors.New("it leads outside the folder")

func LeadsOut(err error) bool {
	return errors.Is(err, ErrLeadsOut) || err != nil && strings.Contains(err.Error(), "path escapes from parent")
}

var ErrNotAFile = errors.New("not a file")

var ErrTooLarge = errors.New("larger than bento reads here")

func OpenPlain(r Root, name string) (File, error) {
	f, err := r.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = &fs.PathError{Op: "open", Path: name, Err: ErrNotAFile}
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func ReadAllMax(f File, name string, max int64) ([]byte, error) {
	if info, err := f.Stat(); err == nil && info.Size() > max {
		return nil, &fs.PathError{Op: "read", Path: name, Err: ErrTooLarge}
	}
	b, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, &fs.PathError{Op: "read", Path: name, Err: ErrTooLarge}
	}
	return b, nil
}

func ReadPlainFile(fsys FS, path string, max int64) ([]byte, error) {
	f, err := fsys.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, &fs.PathError{Op: "open", Path: path, Err: ErrNotAFile}
	}
	return ReadAllMax(f, path, max)
}

func OpenUnder(fsys FS, dir, name string) (File, error) {
	name = filepath.Clean(filepath.FromSlash(name))
	if !filepath.IsLocal(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: ErrLeadsOut}
	}
	r, err := fsys.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	f, err := OpenPlain(r, name)
	if err != nil {
		r.Close()
		return nil, err
	}
	return underFile{f, r}, nil
}

func ReadUnder(fsys FS, dir, name string, max int64) ([]byte, error) {
	f, err := OpenUnder(fsys, dir, name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return ReadAllMax(f, name, max)
}

func PlainFS(r Root) fs.FS { return plainFS{r} }

type plainFS struct{ r Root }

func (p plainFS) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	if info, err := p.r.Lstat(filepath.FromSlash(name)); err == nil && info.IsDir() {
		return p.r.FS().Open(name)
	}
	return OpenPlain(p.r, filepath.FromSlash(name))
}

type underFile struct {
	File
	root Root
}

func (f underFile) Close() error { return errors.Join(f.File.Close(), f.root.Close()) }
