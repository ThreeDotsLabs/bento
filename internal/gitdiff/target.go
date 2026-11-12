package gitdiff

import (
	"context"
	"fmt"

	"github.com/ThreeDotsLabs/bento/internal/git"
)

type Target struct {
	Remote string
	Branch string
}

func Origin(branch string) Target { return Target{Remote: "origin", Branch: branch} }

func (t Target) Ref() string { return "refs/remotes/" + t.Remote + "/" + t.Branch }

func (t Target) String() string { return t.Remote + "/" + t.Branch }

func (t Target) Head(ctx context.Context, r git.Facts) string { return RefHead(ctx, r, t.Ref()) }

func SetUpstream(ctx context.Context, r git.Remotes, local string, t Target) error {
	return r.SetUpstream(ctx, local, t.Remote, git.Ref("refs/heads/"+t.Branch))
}

func RemoteURL(ctx context.Context, r git.Facts, remote string) (string, error) {
	c, err := r.Config(ctx)
	if err != nil {
		return "", err
	}
	for _, rm := range c.Remotes {
		if rm.Name == remote {
			return rm.PushURL, nil
		}
	}
	return "", fmt.Errorf("no remote %s: %w", remote, git.ErrNotFound)
}
