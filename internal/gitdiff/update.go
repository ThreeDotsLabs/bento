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

type UpdateStep string

const (
	UpdateFetch UpdateStep = "fetch"
	UpdateApply UpdateStep = "apply"
)

type Update struct {
	Fetch Target
	Ref   string
	How   git.MergeHow
	Own   bool
}

type UpdateResult struct {
	Err           error
	Output        string
	Stopped       UpdateStep
	NoBranch      bool
	Incoming, Own int
	Conflicts     []string
	Before, After string
	Open          string
}

func openOperation(op git.Operation) string {
	return map[git.Operation]string{git.Rebasing: "rebase", git.Merging: "merge", git.CherryPicking: "cherry-pick", git.Reverting: "revert"}[op]
}

func RunUpdate(ctx context.Context, r git.Real, u Update, began func(UpdateStep, time.Time)) UpdateResult {
	var res UpdateResult
	h, err := r.Head(ctx)
	if err != nil {
		res.Err, res.Output, res.Stopped = err, err.Error(), UpdateApply
		return res
	}
	if open := openOperation(h.Open); open != "" && !u.Own {
		res.Open, res.Stopped = open, UpdateApply
		res.Err = errors.New("a " + open + " is open in the checkout")
		res.Output = res.Err.Error()
		return res
	}
	if u.Fetch.Branch != "" {
		began(UpdateFetch, time.Now())
		if err := FetchBranch(ctx, r, u.Fetch); err != nil {
			res.Err, res.Output, res.Stopped = err, err.Error(), UpdateFetch
			res.NoBranch = errors.Is(err, git.ErrNoRemoteRef)
			return res
		}
	}
	began(UpdateApply, time.Now())
	if ids, err := resolve(ctx, r, u.Ref); err == nil && h.Oid != "" {
		if c, err := compare(ctx, r, h.Oid, ids[0]); err == nil {
			res.Incoming, res.Own = c.OnlyB, c.OnlyA
		}
	}
	res.Before = string(h.Oid)
	op := r.Merge(ctx, git.Ref(u.Ref), u.How)
	var out strings.Builder
	for e := range op.Events() {
		if o, ok := e.(git.Output); ok {
			out.WriteString(o.Text + "\n")
		}
	}
	_, err = op.Wait()
	res.Output = out.String()
	if err != nil {
		res.Err, res.Stopped = err, UpdateApply
		var c *git.ConflictError
		if errors.As(err, &c) {
			res.Conflicts = c.Paths
		}
		return res
	}
	res.After, _ = Head(ctx, r)
	return res
}

var ErrMovedOn = errors.New("the worktree moved on since the update")

type InTheWayError struct{ Path string }

func (e *InTheWayError) Error() string {
	return e.Path + " was written since the update and going back would overwrite it"
}

func (e *InTheWayError) Unwrap() error { return ErrMovedOn }

func UndoUpdate(fsys files.FS, ctx context.Context, r git.Repo, dir, before, after string) error {
	if before == "" || after == "" {
		return errors.New("the update did not say where the branch was")
	}
	st, err := r.Status(ctx, git.StatusOptions{})
	if err != nil || string(st.Head.Oid) != after || len(st.Files) > 0 {
		return ErrMovedOn
	}
	gone, err := r.Files(ctx, git.Commit(git.Oid(before)), git.Commit(git.Oid(after)), git.DiffOptions{})
	if err != nil {
		return err
	}
	for _, f := range gone {
		if f.Kind != git.Deleted {
			continue
		}
		if _, err := fsys.Lstat(filepath.Join(dir, f.Path)); err == nil {
			return &InTheWayError{Path: f.Path}
		}
	}
	err = r.Reset(ctx, git.Oid(before), git.Keep)
	var dirty *git.DirtyError
	if errors.As(err, &dirty) {
		return ErrMovedOn
	}
	return err
}

func AbortUpdate(ctx context.Context, r git.Real) error {
	return r.Abort(ctx)
}
