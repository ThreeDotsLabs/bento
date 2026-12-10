package sshremenv

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"

	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

func (l Link) AttachControl(ctx context.Context, name string, t remenv.Target, rev uint64, id string) (io.ReadWriteCloser, error) {
	c, err := l.SSH.Dial(ctx, name, t, rev)
	if err != nil {
		return nil, err
	}
	return openControl(ctx, c, id)
}

func openControl(ctx context.Context, c net.Conn, id string) (io.ReadWriteCloser, error) {
	stop := context.AfterFunc(ctx, func() { _ = c.Close() })
	defer stop()
	if _, err := c.Write([]byte(remenvapi.StreamMagic)); err != nil {
		_ = c.Close()
		return nil, err
	}
	open := &remenvv1.ClientFrame{Kind: &remenvv1.ClientFrame_Open{Open: &remenvv1.OpenStream{Target: &remenvv1.OpenStream_Control{Control: &remenvv1.AttachControl{TerminalId: id}}}}}
	if err := remenvapi.WriteFrame(c, open); err != nil {
		_ = c.Close()
		return nil, err
	}
	r := bufio.NewReader(c)
	var f remenvv1.ServerFrame
	if err := remenvapi.ReadFrame(r, &f); err != nil {
		_ = c.Close()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	if e := f.GetError(); e != nil {
		_ = c.Close()
		return nil, errors.New(e.GetMessage())
	}
	if f.GetOpened() == nil {
		_ = c.Close()
		return nil, errors.New("the remote environment answered the agent's control with something else")
	}
	return &programStream{c: c, r: r}, nil
}
