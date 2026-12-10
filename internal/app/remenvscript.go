package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/adapters/spawn"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

var _ worktree.RunsScriptsElsewhere = (*remEnvFiles)(nil)

const scriptCols, scriptRows = 200, 50

func (r *remEnvFiles) ScriptRunner(dir string) (worktree.ScriptRunner, bool) {
	id, _, ok := remEnvSplit(dir)
	if !ok {
		return nil, false
	}
	return func(ctx context.Context, dir string, argv, env []string, out io.Writer) error {
		return r.runThere(ctx, core.ID(id), dir, argv, env, out)
	}, true
}

func (r *remEnvFiles) runThere(ctx context.Context, id core.ID, dir string, argv, env []string, out io.Writer) error {
	h, known := r.dir.get(id)
	if !known {
		return fmt.Errorf("%s is in a remote environment no longer in bento", dir)
	}
	link := r.link()
	if link == nil {
		return errors.New("bento has no link to remote environments")
	}
	api, release, err := r.clients.use(h)
	if err != nil {
		return fmt.Errorf("bento's server on %s didn't answer: %w", h.Name, err)
	}
	defer release()
	_, remote, _ := remEnvSplit(dir)
	spec := remenv.TermSpec{Dir: remote, Cols: scriptCols, Rows: scriptRows}
	spec.Argv = append(spec.Argv, noInput...)
	for _, a := range argv {
		spec.Argv = append(spec.Argv, hostPaths(id, a))
	}
	if h.Revision >= remenvapi.CommandSince {
		spec.Command, spec.Argv = shellLine(spec.Argv), nil
	}
	for _, kv := range env {
		spec.Env = append(spec.Env, hostPaths(id, kv))
	}
	term, err := api.CreateTerminal(ctx, spec)
	if err != nil {
		return fmt.Errorf("%s couldn't start the script: %w", h.Name, err)
	}
	defer func() {
		closing, cancel := context.WithTimeout(context.WithoutCancel(ctx), fileCall)
		defer cancel()
		_ = api.CloseTerminal(closing, term)
	}()
	st, err := link.AttachTerminal(ctx, h.Name, h.Target, h.Revision, term)
	if err != nil {
		return fmt.Errorf("bento couldn't read the script's output on %s: %w", h.Name, err)
	}
	done := make(chan struct{})
	defer close(done)
	crash.Go("stopping a remote environment's script", func() {
		select {
		case <-ctx.Done():
			_ = st.Close()
		case <-done:
		}
	})
	defer st.Close()
	for {
		b, exited, code, err := st.Recv()
		if len(b) > 0 {
			_, _ = out.Write(b)
		}
		switch {
		case exited && code != 0:
			return &spawn.ExitError{Code: code}
		case exited:
			return nil
		case ctx.Err() != nil:
			return ctx.Err()
		case err != nil:
			return fmt.Errorf("the link to %s dropped while the script ran: %w", h.Name, err)
		}
	}
}

var noInput = []string{"/bin/sh", "-c", `exec "$@" </dev/null`, "sh"}

func shellLine(argv []string) string {
	quoted := make([]string, len(argv))
	for i, a := range argv {
		quoted[i] = shellQuoteApp(a)
	}
	return strings.Join(quoted, " ")
}

func hostPaths(id core.ID, s string) string {
	return strings.ReplaceAll(s, remenv.RemEnvPath(string(id), ""), "/")
}
