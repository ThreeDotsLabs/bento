package sshremenv

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

func (l Link) AttachProgram(ctx context.Context, name string, t remenv.Target, rev uint64, sp remenv.ProgramSpec, stderr io.Writer) (io.ReadWriteCloser, error) {
	c, err := l.SSH.Dial(ctx, name, t, rev)
	if err != nil {
		return nil, err
	}
	return openProgram(c, sp, stderr)
}

func openProgram(c net.Conn, sp remenv.ProgramSpec, stderr io.Writer) (io.ReadWriteCloser, error) {
	if _, err := c.Write([]byte(remenvapi.StreamMagic)); err != nil {
		_ = c.Close()
		return nil, err
	}
	open := &remenvv1.ClientFrame{Kind: &remenvv1.ClientFrame_Open{Open: &remenvv1.OpenStream{Target: &remenvv1.OpenStream_Program{Program: &remenvv1.AttachProgram{
		Server: sp.Server, WorktreeDir: sp.WorktreeDir, RepoDir: sp.RepoDir, Image: sp.Image, ImageUser: sp.ImageUser,
		Docker: string(sp.Docker), Git: sp.Git, NoNetwork: sp.NoNetwork, Network: netRule(sp.Network),
		ToolsLock: sp.ToolsLock, Tools: sp.Tools, Stderr: stderr != nil}}}}}
	if err := remenvapi.WriteFrame(c, open); err != nil {
		_ = c.Close()
		return nil, err
	}
	r := bufio.NewReader(c)
	var f remenvv1.ServerFrame
	if err := remenvapi.ReadFrame(r, &f); err != nil {
		_ = c.Close()
		return nil, err
	}
	if e := f.GetError(); e != nil {
		_ = c.Close()
		return nil, programError(e.GetMessage())
	}
	return &programStream{c: c, r: r, stderr: stderr}, nil
}

func programError(msg string) error {
	if rest, ok := strings.CutPrefix(msg, remenv.ErrNoProgram.Error()); ok {
		return fmt.Errorf("%w%s", remenv.ErrNoProgram, rest)
	}
	return errors.New(msg)
}

type programStream struct {
	c      net.Conn
	r      *bufio.Reader
	stderr io.Writer
	mu     sync.Mutex
	left   []byte
}

func (p *programStream) Read(b []byte) (int, error) {
	for len(p.left) == 0 {
		var f remenvv1.ServerFrame
		if err := remenvapi.ReadFrame(p.r, &f); err != nil {
			return 0, err
		}
		switch {
		case f.GetError() != nil:
			return 0, programError(f.GetError().GetMessage())
		case f.GetExited() != nil:
			return 0, io.EOF
		case len(f.GetStderr()) > 0 && p.stderr != nil:
			_, _ = p.stderr.Write(f.GetStderr())
		}
		p.left = f.GetOutput()
	}
	n := copy(b, p.left)
	p.left = p.left[n:]
	return n, nil
}

func (p *programStream) Write(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := remenvapi.WriteFrame(p.c, &remenvv1.ClientFrame{Kind: &remenvv1.ClientFrame_Input{Input: b}}); err != nil {
		return 0, err
	}
	return len(b), nil
}

func (p *programStream) Close() error {
	p.mu.Lock()
	_ = remenvapi.WriteFrame(p.c, &remenvv1.ClientFrame{Kind: &remenvv1.ClientFrame_Close{Close: &remenvv1.CloseStream{}}})
	p.mu.Unlock()
	return p.c.Close()
}
