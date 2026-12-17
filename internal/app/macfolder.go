package app

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

type macFolder struct {
	root files.Root
	base string
}

func openMacFolder(fsys files.FS, base string) (*macFolder, error) {
	if err := fsys.MkdirAll(base, 0o700); err != nil {
		return nil, err
	}
	return macFolderAt(fsys, base)
}

func macFolderAt(fsys files.FS, base string) (*macFolder, error) {
	r, err := fsys.OpenRoot(base)
	if err != nil {
		return nil, err
	}
	f, err := files.Fence(r)
	if err != nil {
		r.Close()
		return nil, err
	}
	return &macFolder{root: f, base: filepath.Clean(base)}, nil
}

func (m *macFolder) Close() { _ = m.root.Close() }

func (m *macFolder) rel(p string) (string, error) {
	r, err := filepath.Rel(m.base, p)
	if err != nil || !filepath.IsLocal(r) && r != "." {
		return "", &fs.PathError{Op: "open", Path: p, Err: fmt.Errorf("not below %s: %w", m.base, files.ErrFenced)}
	}
	return r, nil
}

var errLinked = fmt.Errorf("a file with another name (a hard link): %w", files.ErrFenced)

func oneName(f files.File) error {
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok && st.Nlink > 1 {
		return &fs.PathError{Op: "open", Path: f.Name(), Err: errLinked}
	}
	return nil
}

func (m *macFolder) Open(p string) (files.File, error) {
	r, err := m.rel(p)
	if err != nil {
		return nil, err
	}
	f, err := m.root.Open(r)
	if err != nil {
		return nil, err
	}
	if err := oneName(f); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func (m *macFolder) ReadFile(p string) ([]byte, error) {
	f, err := m.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return files.ReadAllMax(f, p, maxTranscript)
}

const maxTranscript = 1 << 30

func (m *macFolder) WriteFile(p string, data []byte) error {
	r, err := m.rel(p)
	if err != nil {
		return err
	}
	if err := m.root.MkdirAll(filepath.Dir(r), 0o700); err != nil {
		return err
	}
	return files.Replace(m.root, r, data, 0o600)
}

func (m *macFolder) Append(p string, data []byte) error {
	r, err := m.rel(p)
	if err != nil {
		return err
	}
	f, err := m.root.OpenFile(r, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	if err := oneName(f); err != nil {
		f.Close()
		return err
	}
	_, werr := f.Write(data)
	return errors.Join(werr, f.Close())
}

func (m *macFolder) Lstat(p string) (fs.FileInfo, error) {
	r, err := m.rel(p)
	if err != nil {
		return nil, err
	}
	return m.root.Lstat(r)
}

func (m *macFolder) MkdirAll(p string) error {
	r, err := m.rel(p)
	if err != nil {
		return err
	}
	return m.root.MkdirAll(r, 0o700)
}

func (m *macFolder) ReadDir(p string) ([]fs.DirEntry, error) {
	r, err := m.rel(p)
	if err != nil {
		return nil, err
	}
	return files.ReadDirIn(m.root, r)
}

type transcriptFile struct {
	files.File
	m *macFolder
}

func (f transcriptFile) Close() error {
	err := f.File.Close()
	f.m.Close()
	return err
}

func openTranscript(fsys files.FS, file string) (files.File, error) {
	m, err := macFolderAt(fsys, filepath.Dir(file))
	if err != nil {
		return nil, err
	}
	f, err := m.Open(file)
	if err != nil {
		m.Close()
		return nil, err
	}
	return transcriptFile{File: f, m: m}, nil
}

func readTranscript(fsys files.FS, file string) ([]byte, error) {
	f, err := openTranscript(fsys, file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return files.ReadAllMax(f, file, maxTranscript)
}
