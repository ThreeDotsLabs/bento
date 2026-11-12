package worktree

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/ThreeDotsLabs/bento/internal/git"
)

var ErrForgotten = errors.New("git no longer knows this worktree")

func (t Tool) Restore(kept, path string) error {
	if _, err := t.Files.Stat(kept); err != nil {
		return fmt.Errorf("the checkout is no longer kept: %w", err)
	}
	if _, err := t.Files.Lstat(path); err == nil {
		return fmt.Errorf("%s exists again", path)
	}
	if err := t.Files.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := t.Files.Rename(kept, path); err != nil {
		return err
	}
	r := t.repo(path)
	if _, err := r.Paths(context.Background()); err != nil {
		_ = t.Files.Rename(path, kept)
		return ErrForgotten
	}
	_ = r.Unlock(context.Background(), path)
	return nil
}

func (t Tool) Discard(dir, kept, path string) {
	ctx, r := context.Background(), t.repo(dir)
	_ = r.Unlock(ctx, path)
	_, _ = r.Remove(ctx, path, true).Wait()
	_ = r.Prune(ctx, forgetStaleAfter)
	if filepath.Base(filepath.Dir(kept)) != trashDir {
		return
	}
	_ = t.Files.RemoveAll(kept)
	sweepTrash(t.Files, filepath.Dir(kept))
}

func (t Tool) LeftKept(dir string) []string {
	list, err := t.repo(dir).List(context.Background())
	if err != nil {
		return nil
	}
	var left []string
	for _, w := range list {
		if w.Locked != keptReason || w.Path == "" {
			continue
		}
		if _, err := t.Files.Lstat(w.Path); err != nil {
			left = append(left, w.Path)
		}
	}
	return left
}

func (t Tool) ForgetKept(dir string, paths []string) {
	if len(paths) == 0 {
		return
	}
	ctx, r := context.Background(), t.repo(dir)
	for _, path := range paths {
		_ = r.Unlock(ctx, path)
		_, _ = r.Remove(ctx, path, true).Wait()
	}
	if trash, err := trashOf(t.Files, ctx, r); err == nil {
		sweepTrash(t.Files, trash)
	}
}

const unmergedListed = 50

func Unmerged(r, at git.Repo, branch string) (base string, commits []string, loose bool, err error) {
	ctx := context.Background()
	base = DefaultBranch(r)
	log := func(in git.History, q git.LogQuery) ([]string, error) {
		q.Limit = unmergedListed
		list, err := in.Log(ctx, q)
		if err != nil {
			return nil, err
		}
		var lines []string
		for _, c := range list {
			lines = append(lines, c.Short+" "+c.Subject)
		}
		return lines, nil
	}
	named := branch != "" && branch != "HEAD"
	h, err := at.Head(ctx)
	if err != nil {
		return base, nil, false, err
	}
	if !named || h.Branch == "" {
		if h.Oid != "" {
			if commits, err = log(at, git.LogQuery{Include: []git.Oid{h.Oid}, ExcludeRefs: []string{"refs/heads/", "refs/remotes/"}}); err != nil {
				return base, nil, false, err
			}
		}
		loose = len(commits) > 0
	}
	if !named || branch == base {
		return base, commits, loose, nil
	}
	got, err := r.Resolve(ctx, git.Ref("refs/heads/"+branch), git.Ref("refs/heads/"+base), git.Ref("refs/remotes/origin/"+base))
	if err != nil {
		return base, nil, false, err
	}
	tip := got[git.Ref("refs/heads/"+branch)]
	if tip == "" || integrated(ctx, r, base, branch) {
		return base, commits, loose, nil
	}
	q := git.LogQuery{Include: []git.Oid{tip}}
	if target := integrationTarget(ctx, r, base, got); target != "" {
		q.Exclude = []git.Oid{target}
	}
	own, err := log(r, q)
	if err != nil {
		return base, nil, false, err
	}
	return base, append(commits, own...), loose, nil
}
