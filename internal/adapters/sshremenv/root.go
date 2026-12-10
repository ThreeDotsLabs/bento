package sshremenv

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

func (s *SSH) RootLogsIn(ctx context.Context, remEnv string, t remenv.Target) bool {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	c, done, _, err := s.commandLogged(ctx, remEnv, t.AsRoot(), false, "true")
	if err != nil {
		return false
	}
	defer done()
	c.Args = slices.Insert(c.Args, 1, "-o", "BatchMode=yes")
	c.WaitDelay = pipesWait
	return c.Run() == nil
}

func (s *SSH) RunAsRoot(ctx context.Context, remEnv string, t remenv.Target, l remenv.RootLines, out func([]byte)) error {
	l.ForAdmin = true
	c, done, said, err := s.commandLogged(ctx, remEnv, t.AsRoot(), false, "/bin/sh", "-s")
	if err != nil {
		return err
	}
	defer done()
	c.Args = slices.Insert(c.Args, 1, "-o", "BatchMode=yes")
	c.Stdin = strings.NewReader(l.Script() + "\n")
	var printed []byte
	w := &outWriter{f: func(b []byte) {
		printed = append(printed, b...)
		if n := len(printed); n > remenv.RootOutKept {
			printed = printed[n-remenv.RootOutKept:]
		}
		out(b)
	}}
	c.Stdout, c.Stderr = w, w
	c.WaitDelay = pipesWait
	err = c.Run()
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil
	}
	if err != nil {
		if ce := s.classified(err, said()); ce != err {
			return ce
		}
		return remenv.RootStopped(remEnv, t.AsRoot().Dest, string(printed), err)
	}
	return nil
}

type outWriter struct{ f func([]byte) }

func (w *outWriter) Write(p []byte) (int, error) {
	w.f(slices.Clone(p))
	return len(p), nil
}

var _ io.Writer = (*outWriter)(nil)
