package gitdiff

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
)

type KeptIndex struct {
	fsys   files.FS
	repo   git.Repo
	dir    string
	file   string
	was    []byte
	mode   fs.FileMode
	at     time.Time
	head   string
	staged string
}

func KeepIndex(fsys files.FS, ctx context.Context, r git.Repo) (*KeptIndex, error) {
	p, err := r.Paths(ctx)
	if err != nil {
		return nil, err
	}
	k := &KeptIndex{fsys: fsys, repo: r, dir: p.GitDir, file: "index"}
	root, err := gitRoot(fsys, k.dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	st, err := root.Lstat(k.file)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, &fs.PathError{Op: "open", Path: filepath.Join(k.dir, k.file), Err: fmt.Errorf("not a plain file: %w", files.ErrFenced)}
	}
	if k.was, err = files.ReadIn(root, k.file, maxIndex); err != nil {
		return nil, err
	}
	k.mode, k.at = st.Mode().Perm(), st.ModTime()
	k.head, _ = Head(ctx, r)
	return k, nil
}

func (k *KeptIndex) Staged(ctx context.Context) error {
	sum, err := indexSum(ctx, k.repo)
	k.staged = sum
	return err
}

func (k *KeptIndex) PutBack(ctx context.Context) (bool, error) {
	if head, _ := Head(ctx, k.repo); head != k.head {
		return false, nil
	}
	if k.staged != "" {
		if sum, err := indexSum(ctx, k.repo); err != nil || sum != k.staged {
			return false, err
		}
	}
	root, err := gitRoot(k.fsys, k.dir)
	if err != nil {
		return false, err
	}
	defer root.Close()
	lock := k.file + ".lock"
	f, err := root.OpenFile(lock, os.O_WRONLY|os.O_CREATE|os.O_EXCL, k.mode)
	if err != nil {
		return false, fmt.Errorf("the index is in use by another git: %w", err)
	}
	_, err = f.Write(k.was)
	timed := err == nil && setTimes(f, k.at)
	if err = errors.Join(err, f.Close()); err == nil {
		err = root.Rename(lock, k.file)
	}
	if err != nil {
		_ = root.Remove(lock)
		return false, err
	}
	if !timed {
		_ = k.fsys.Chtimes(filepath.Join(k.dir, k.file), k.at, k.at)
	}
	return true, nil
}

func setTimes(f files.File, at time.Time) bool {
	fd, ok := f.(interface{ Fd() uintptr })
	if !ok {
		return false
	}
	tv := unix.NsecToTimeval(at.UnixNano())
	return unix.Futimes(int(fd.Fd()), []unix.Timeval{tv, tv}) == nil
}

func indexSum(ctx context.Context, r git.Repo) (string, error) {
	sum := sha1.New()
	staged, err := r.Files(ctx, git.AtHead, git.Index, git.DiffOptions{})
	switch {
	case errors.Is(err, git.ErrNoCommits):
		paths, err := r.Tracked(ctx)
		if err != nil {
			return "", err
		}
		blobs, err := r.Blobs(ctx, git.Index, paths...)
		if err != nil {
			return "", err
		}
		for _, p := range paths {
			fmt.Fprintf(sum, "%o %s\t%s\x00", blobs[p].Mode, blobs[p].Oid, p)
		}
	case err != nil:
		return "", err
	default:
		for _, f := range staged {
			fmt.Fprintf(sum, "%d %o %s\t%s\x00", f.Kind, f.NewMode, f.NewBlob, f.Path)
		}
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}
