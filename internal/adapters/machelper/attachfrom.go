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
	return sshremenv.CountedAttachOn(c, id, from, foreground)
}
