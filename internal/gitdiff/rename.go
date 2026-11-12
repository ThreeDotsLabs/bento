package gitdiff

import (
	"context"

	"github.com/ThreeDotsLabs/bento/internal/git"
)

func MoveTracked(ctx context.Context, r git.Staging, from, to string) error {
	return r.Move(ctx, from, to)
}
