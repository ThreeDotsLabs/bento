package gitdiff

import (
	"context"

	"github.com/ThreeDotsLabs/bento/internal/git"
)

const StashRef git.Ref = "refs/stash"

func StashTop(ctx context.Context, r git.Facts) (git.Oid, error) {
	ids, err := r.Resolve(ctx, StashRef)
	if err != nil {
		return "", err
	}
	return ids[StashRef], nil
}

type PullStart struct {
	Top     git.Oid
	Head    git.Oid
	Changed bool
	Files   map[string]git.Oid
}

func StartOfPull(ctx context.Context, r git.Repo) (PullStart, error) {
	top, err := StashTop(ctx, r)
	if err != nil {
		return PullStart{}, err
	}
	st, err := r.Status(ctx, git.StatusOptions{})
	if err != nil {
		return PullStart{}, err
	}
	start := PullStart{Top: top, Head: st.Head.Oid, Changed: len(st.Files) > 0}
	var paths []string
	for _, f := range st.Files {
		if f.Kind != git.Deleted {
			paths = append(paths, f.Path)
		}
	}
	if len(paths) > 0 {
		blobs, err := r.Blobs(ctx, git.Worktree, paths...)
		if err != nil {
			return PullStart{}, err
		}
		start.Files = map[string]git.Oid{}
		for p, b := range blobs {
			start.Files[p] = b.Oid
		}
	}
	return start, nil
}

type KeptStash struct {
	Oid       git.Oid
	Conflicts []string
}

const stashLook = 50

func KeptAutostash(ctx context.Context, r git.Repo, start PullStart) (KeptStash, bool, error) {
	if !start.Changed || start.Head == "" {
		return KeptStash{}, false, nil
	}
	top, err := StashTop(ctx, r)
	if err != nil || top == "" || top == start.Top {
		return KeptStash{}, false, err
	}
	log, err := r.Reflog(ctx, StashRef, stashLook)
	if err != nil {
		return KeptStash{}, false, err
	}
	for _, e := range log {
		if e.Oid == start.Top {
			break
		}
		if e.Text != "autostash" {
			continue
		}
		c, err := r.Log(ctx, git.LogQuery{Include: []git.Oid{e.Oid}, Limit: 1})
		if err != nil {
			return KeptStash{}, false, err
		}
		if len(c) == 0 || len(c[0].Parents) == 0 || c[0].Parents[0] != start.Head {
			continue
		}
		if mine, err := holds(ctx, r, e.Oid, start.Files); err != nil || !mine {
			if err != nil {
				return KeptStash{}, false, err
			}
			continue
		}
		k := KeptStash{Oid: e.Oid}
		st, err := r.Status(ctx, git.StatusOptions{})
		if err != nil {
			return k, true, err
		}
		for _, f := range st.Files {
			if f.Kind == git.Unmerged {
				k.Conflicts = append(k.Conflicts, f.Path)
			}
		}
		return k, true, nil
	}
	return KeptStash{}, false, nil
}

func holds(ctx context.Context, r git.Repo, stash git.Oid, files map[string]git.Oid) (bool, error) {
	if len(files) == 0 {
		return true, nil
	}
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	got, err := r.Blobs(ctx, git.Commit(stash), paths...)
	if err != nil {
		return false, err
	}
	for p, oid := range files {
		if got[p].Oid != oid {
			return false, nil
		}
	}
	return true, nil
}
