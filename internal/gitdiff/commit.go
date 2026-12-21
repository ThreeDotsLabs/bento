package gitdiff

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
)

var commitHooks = []string{"pre-commit", "prepare-commit-msg", "commit-msg", "post-commit"}

const PostCommit = "post-commit"

func CommitHooks(fsys files.FS, ctx context.Context, r git.Facts) []string {
	p, err := r.Paths(ctx)
	if err != nil || p.Hooks == "" {
		return nil
	}
	var out []string
	for _, name := range commitHooks {
		st, err := fsys.Stat(filepath.Join(p.Hooks, name))
		if err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0 {
			out = append(out, name)
		}
	}
	return out
}

type CommitWatch struct {
	Line      func(line string)
	HookStart func(name string, at time.Time)
	HookEnd   func(name string, code int, at time.Time)
}

type CommitResult struct {
	Output    string
	Err       error
	Cancelled bool
	Committed bool
	OID       string
	Hook      string
	HookCode  int
}

func RunCommit(ctx context.Context, r git.Staging, message string, amend bool, env []string, hooks string, watch CommitWatch) CommitResult {
	op := r.Commit(ctx, git.CommitRequest{Message: message, Amend: amend, Env: env, HooksPath: hooks})
	var out strings.Builder
	var res CommitResult
	for e := range op.Events() {
		switch e := e.(type) {
		case git.Output:
			out.WriteString(e.Text + "\n")
			if watch.Line != nil {
				watch.Line(e.Text)
			}
		case git.HookStarted:
			if watch.HookStart != nil {
				watch.HookStart(e.Hook, e.At)
			}
		case git.HookEnded:
			if e.Code != 0 && res.Hook == "" {
				res.Hook, res.HookCode = e.Hook, e.Code
			}
			if watch.HookEnd != nil {
				watch.HookEnd(e.Hook, e.Code, e.At)
			}
		}
	}
	oid, err := op.Wait()
	res.Output, res.Err = out.String(), err
	res.Committed, res.OID = oid != "", string(oid)
	if errors.Is(err, context.Canceled) && ctx.Err() != nil {
		res.Cancelled = true
	}
	return res
}
