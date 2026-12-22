package machelper

import (
	"context"

	"github.com/ThreeDotsLabs/bento/internal/adapters/sshremenv"
	"github.com/ThreeDotsLabs/bento/internal/helper"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

var _ helper.FromAttacher = Link{}

func (l Link) AttachTerminalFrom(ctx context.Context, id string, from *uint64, foreground func(remenv.Front)) (remenv.TermStream, error) {
	c, err := l.dial(ctx)
	if err != nil {
		return nil, err
	}
	s, err := sshremenv.CountedAttachOn(ctx, c, id, from, foreground)
	if err != nil && ctx.Err() != nil {
		return nil, l.noAnswer(err)
	}
	return s, err
}
