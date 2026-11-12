package gitdiff

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/git"
)

type MergeFacts struct {
	Read      bool
	Resolved  []string
	Conflicts []string
	From      string
	Brings    int
}

func MergeFactsOf(ctx context.Context, r git.Real, oid string) (MergeFacts, error) {
	var m MergeFacts
	parents, err := Parents(ctx, r, oid)
	if err != nil {
		return m, err
	}
	if len(parents) < 2 {
		return m, fmt.Errorf("%s is not a merge", shortOID(oid))
	}
	m.From = BranchOf(ctx, r, parents[1])
	brings, err := r.Files(ctx, git.Commit(git.Oid(parents[0])), git.Commit(git.Oid(oid)), git.DiffOptions{})
	if err != nil {
		return m, err
	}
	m.Brings = len(brings)
	files, conflicts, err := r.RemergeFiles(ctx, git.Oid(oid))
	switch {
	case errors.Is(err, git.ErrNoRemerge):
		return m, nil
	case err != nil:
		return m, err
	}
	m.Read = true
	for _, f := range files {
		m.Resolved = append(m.Resolved, f.Path)
	}
	m.Conflicts = conflicts
	return m, nil
}

func Parents(ctx context.Context, r git.History, oid string) ([]string, error) {
	log, err := r.Log(ctx, git.LogQuery{Include: []git.Oid{git.Oid(oid)}, Limit: 1})
	if err != nil {
		return nil, err
	}
	if len(log) == 0 {
		return nil, fmt.Errorf("no commit %s: %w", shortOID(oid), git.ErrNotFound)
	}
	var parents []string
	for _, p := range log[0].Parents {
		parents = append(parents, string(p))
	}
	return parents, nil
}

func BranchOf(ctx context.Context, r git.Real, oid string) string {
	for _, refs := range []string{"refs/remotes/*", "refs/heads/*"} {
		name, err := r.NameRev(ctx, git.Oid(oid), refs)
		if err != nil || name == "" {
			continue
		}
		if i := strings.IndexAny(name, "~^"); i >= 0 {
			name = name[:i]
		}
		if name = strings.TrimPrefix(name, "remotes/"); name != "" {
			return name
		}
	}
	return shortOID(oid)
}

func shortOID(oid string) string {
	if len(oid) > 7 {
		return oid[:7]
	}
	return oid
}

var errNoRemerge = git.ErrNoRemerge

func RemergeChanges(ctx context.Context, r git.Real, oid string) (Changes, error) {
	files, _, err := r.RemergeFiles(ctx, git.Oid(oid))
	if err != nil {
		return Changes{}, err
	}
	ch := rangeChanges(files)
	for i := range ch.Files {
		ch.Files[i].OldPath = ""
	}
	return ch, nil
}

func RemergeDiff(ctx context.Context, r git.Real, oid, path string) (FileDiff, error) {
	d, err := r.RemergeDiff(ctx, git.Oid(oid), path)
	if err != nil {
		return FileDiff{}, err
	}
	return fileDiffOf(d), nil
}
