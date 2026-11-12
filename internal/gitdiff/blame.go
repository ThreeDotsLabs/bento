package gitdiff

import (
	"context"

	"github.com/ThreeDotsLabs/bento/internal/git"
)

const IgnoreRevsFile = git.IgnoreRevsFile

type BlameCommit = git.BlameCommit

type Blame = git.Blame

func ReadBlame(ctx context.Context, r git.Real, rev, path string) (Blame, error) {
	ids, err := resolve(ctx, r, rev)
	if err != nil {
		return Blame{}, err
	}
	return r.Blame(ctx, ids[0], path)
}
