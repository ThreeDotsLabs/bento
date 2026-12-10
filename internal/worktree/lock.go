package worktree

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

type Lock struct {
	On     bool
	Reason string
}

const bentosLock = "bento: "

func (l Lock) Users() bool { return l.On && !strings.HasPrefix(l.Reason, bentosLock) }

func LockOf(ctx context.Context, fsys files.FS, r git.Worktrees, path string) (Lock, error) {
	list, err := r.List(ctx)
	if err != nil {
		return Lock{}, err
	}
	info, ok := listed(fsys, list, path)
	if !ok || info.Locked == "" {
		return Lock{}, nil
	}
	if info.Locked == "locked" {
		return Lock{On: true}, nil
	}
	return Lock{On: true, Reason: info.Locked}, nil
}

func Listed(ctx context.Context, fsys files.FS, r git.Worktrees, path string) (git.WorktreeInfo, bool, error) {
	list, err := r.List(ctx)
	if err != nil {
		return git.WorktreeInfo{}, false, err
	}
	info, ok := listed(fsys, list, path)
	return info, ok, nil
}

func listed(fsys files.FS, list []git.WorktreeInfo, path string) (git.WorktreeInfo, bool) {
	own := filepath.Clean(path)
	if _, there, ok := remenv.SplitRemEnvPath(path); ok {
		own = filepath.Clean(there)
	}
	for _, w := range list {
		if w.Main {
			continue
		}
		p := filepath.Clean(w.Path)
		if p == filepath.Clean(path) || p == own {
			return w, true
		}
	}
	for _, w := range list {
		if !w.Main && filepath.Base(w.Path) == filepath.Base(path) && samePlace(fsys, filepath.Dir(w.Path), filepath.Dir(path)) {
			return w, true
		}
	}
	return git.WorktreeInfo{}, false
}

func KeepUnheldListed(fsys files.FS, r git.Repo, path string, ref git.Ref) (bool, error) {
	ctx := context.Background()
	info, ok, err := Listed(ctx, fsys, r, path)
	if err != nil {
		return false, err
	}
	if !ok || info.Branch != "" || info.Head == "" {
		return false, nil
	}
	held, err := heldByRef(ctx, r, info.Head)
	if err != nil || held {
		return false, err
	}
	if err := r.UpdateRef(ctx, ref, info.Head, "", "bento: removal keeps its commits"); err != nil {
		return false, err
	}
	return true, nil
}

func putLock(ctx context.Context, fsys files.FS, r git.Worktrees, path string, l Lock) error {
	if !l.Users() {
		return nil
	}
	now, err := LockOf(ctx, fsys, r, path)
	if err != nil {
		return err
	}
	if now == l {
		return nil
	}
	if now.On {
		if err := r.Unlock(ctx, path); err != nil {
			return err
		}
	}
	if err := r.Lock(ctx, path, l.Reason); err != nil {
		return fmt.Errorf("putting its lock back: %w", err)
	}
	return nil
}

func (t Tool) PutLockBack(path string, l Lock) error {
	return putLock(context.Background(), t.Files, t.repo(path), path, l)
}
