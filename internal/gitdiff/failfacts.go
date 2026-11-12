package gitdiff

import (
	"context"

	"github.com/ThreeDotsLabs/bento/internal/git"
)

func ConflictedFiles(ctx context.Context, r git.Changes) ([]string, error) {
	st, err := r.Status(ctx, git.StatusOptions{})
	if err != nil {
		return nil, err
	}
	var files []string
	for _, f := range st.Files {
		if f.Kind == git.Unmerged {
			files = append(files, f.Path)
		}
	}
	return files, nil
}

func MergeConflicts(ctx context.Context, r git.Real, ours, theirs string) []string {
	ids, err := resolve(ctx, r, ours, theirs)
	if err != nil {
		return nil
	}
	_, conflicts, err := r.MergeTree(ctx, ids[0], ids[1])
	if err != nil {
		return nil
	}
	return conflicts
}
