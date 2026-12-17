package git

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/gitcmd"
	"github.com/ThreeDotsLabs/bento/internal/crash"
)

func (r *repo) List(ctx context.Context) ([]WorktreeInfo, error) {
	out, err := r.read(ctx, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}
	return parseWorktrees(out), nil
}

func parseWorktrees(out string) []WorktreeInfo {
	var list []WorktreeInfo
	var cur *WorktreeInfo
	for _, l := range strings.Split(out, "\x00") {
		switch {
		case l == "":
			cur = nil
		case strings.HasPrefix(l, "worktree "):
			p := strings.TrimPrefix(l, "worktree ")
			if !filepath.IsAbs(p) || filepath.Clean(p) != p {
				cur = nil
				continue
			}
			list = append(list, WorktreeInfo{Path: p, Main: len(list) == 0})
			cur = &list[len(list)-1]
		case cur == nil:
		case strings.HasPrefix(l, "HEAD "):
			cur.Head = oidOf(strings.TrimPrefix(l, "HEAD "))
		case strings.HasPrefix(l, "branch "):
			cur.Branch = strings.TrimPrefix(strings.TrimPrefix(l, "branch "), "refs/heads/")
		case l == "locked":
			cur.Locked = "locked"
		case strings.HasPrefix(l, "locked "):
			cur.Locked = strings.TrimPrefix(l, "locked ")
		}
	}
	return list
}

func (r *repo) Add(ctx context.Context, w AddWorktree) Op[Event, struct{}] {
	args := []string{"worktree", "add"}
	switch {
	case w.Branch == "" && w.Base != "":
		args = append(args, "--detach", "--end-of-options", w.Path, string(w.Base))
	case w.New:
		args = append(args, "--no-track", "-b", w.Branch, "--end-of-options", w.Path)
		if w.Base != "" {
			args = append(args, string(w.Base))
		}
	default:
		args = append(args, "--end-of-options", w.Path, w.Branch)
	}
	return r.long(ctx, "git worktree add", args...)
}

func (r *repo) long(ctx context.Context, what string, args ...string) Op[Event, struct{}] {
	o := newOp[struct{}]()
	cmd := gitcmd.Command(r.fsys, r.top, args...)
	run, err := start(ctx, cmd, progressOrOutput(o.Emit), nil)
	if err != nil {
		o.Finish(struct{}{}, err)
		return o
	}
	crash.Go(what, func() {
		err := run.wait(ctx)
		out := run.lines.output()
		switch {
		case err == nil:
			o.Finish(struct{}{}, nil)
		case ctx.Err() != nil:
			o.Finish(struct{}{}, ctx.Err())
		default:
			o.Finish(struct{}{}, r.worktreeError(err, out, args))
		}
	})
	return o
}

func (r *repo) worktreeError(err error, out string, args []string) error {
	if strings.Contains(out, "contains modified or untracked files") && len(args) > 0 {
		path := args[len(args)-1]
		files, _ := gitcmd.RunNow(r.fsys, path, "status", "--porcelain", "-z", "--untracked-files=all")
		d := &DirtyError{}
		for _, rec := range strings.Split(files, "\x00") {
			if len(rec) > 3 {
				d.Files = append(d.Files, rec[3:])
			}
		}
		return d
	}
	return failure(err, out)
}

func (r *repo) Remove(ctx context.Context, path string, force bool) Op[Event, struct{}] {
	args := []string{"worktree", "remove"}
	if force {
		args = append(args, "--force")
	}
	return r.long(ctx, "git worktree remove", append(args, path)...)
}

func (r *repo) Lock(ctx context.Context, path, reason string) error {
	args := []string{"worktree", "lock"}
	if reason != "" {
		args = append(args, "--reason", reason)
	}
	_, err := r.read(ctx, append(args, path)...)
	return err
}

func (r *repo) Unlock(ctx context.Context, path string) error {
	_, err := r.read(ctx, "worktree", "unlock", path)
	return err
}

func (r *repo) Prune(ctx context.Context, expire time.Duration) error {
	when := "now"
	if expire > 0 {
		when = strconv.Itoa(int(expire/time.Second)) + ".seconds.ago"
	}
	_, err := r.read(ctx, "worktree", "prune", "--expire="+when)
	return err
}

func (r *repo) DeleteBranch(ctx context.Context, branch string) error {
	_, err := r.read(ctx, "branch", "-D", "--end-of-options", branch)
	return err
}

func (r *repo) RenameBranch(ctx context.Context, from, to string) error {
	_, err := r.read(ctx, "branch", "-m", "--end-of-options", from, to)
	return err
}
