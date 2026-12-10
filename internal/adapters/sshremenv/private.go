package sshremenv

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

type privateFolder struct {
	path string
	made fs.FileInfo
}

func makePrivate(fsys files.FS, base, pattern string) (*privateFolder, error) {
	if base == "" || fsys == nil {
		return nil, errors.New("no folder to make it in")
	}
	if err := safeChain(fsys, base); err != nil {
		return nil, err
	}
	dir, err := fsys.MkdirTemp(base, pattern)
	if err != nil {
		return nil, err
	}
	info, err := ownPrivate(fsys, dir)
	if err != nil {
		_ = fsys.Remove(dir)
		return nil, err
	}
	return &privateFolder{path: dir, made: info}, nil
}

func (p *privateFolder) still(fsys files.FS) bool {
	if p == nil {
		return false
	}
	info, err := ownPrivate(fsys, p.path)
	return err == nil && os.SameFile(info, p.made)
}

func ownPrivate(fsys files.FS, dir string) (fs.FileInfo, error) {
	info, err := fsys.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode()&fs.ModeSymlink != 0 || info.Mode().Perm()&0o077 != 0 {
		return nil, errors.New(dir + " is not a folder of the user's alone")
	}
	if uid, ok := ownerOf(info); !ok || uid != os.Getuid() {
		return nil, errors.New(dir + " is another user's")
	}
	return info, nil
}

func safeChain(fsys files.FS, base string) error {
	real, err := fsys.EvalSymlinks(base)
	if err != nil {
		return err
	}
	for p := filepath.Clean(real); ; p = filepath.Dir(p) {
		info, err := fsys.Lstat(p)
		if err != nil {
			return err
		}
		if !info.IsDir() || info.Mode()&fs.ModeSymlink != 0 {
			return errors.New(p + " is not a folder")
		}
		uid, ok := ownerOf(info)
		if !ok || uid != 0 && uid != os.Getuid() {
			return errors.New(p + " is another user's")
		}
		if info.Mode().Perm()&0o022 != 0 && (info.Mode()&fs.ModeSticky == 0 || uid != 0) {
			return errors.New(p + " lets others rename what is in it")
		}
		if p == "/" || p == filepath.Dir(p) {
			return nil
		}
	}
}

func ownerOf(info fs.FileInfo) (int, bool) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false
	}
	return int(st.Uid), true
}
