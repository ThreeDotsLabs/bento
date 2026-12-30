package app

import (
	"context"
	"slices"
	"strconv"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

type besidePick struct {
	branch       string
	tried        bool
	skipped, why string
	left         []string
}

func besideIn(ctx context.Context, there git.Repo, branch string, tries []core.StoppedTry, owns func(oid string) bool) besidePick {
	list, _ := there.List(ctx)
	inFolder := func(b string) bool {
		return slices.ContainsFunc(list, func(w git.WorktreeInfo) bool { return w.Branch == b })
	}
	var out besidePick
	for n := 2; n < 100 && out.branch == ""; n++ {
		b := branch + "-" + strconv.Itoa(n)
		i := slices.IndexFunc(tries, func(t core.StoppedTry) bool { return t.Branch == b })
		if i < 0 {
			if !inFolder(b) && !worktree.BranchExists(there, b) {
				out.branch = b
			}
			continue
		}
		switch why := triedHolds(ctx, there, b, tries[i], inFolder(b), owns); {
		case why == "":
			out.branch, out.tried = b, true
		case why == triedGone:
			out.branch = b
		case out.skipped == "":
			out.skipped, out.why = b, why
		}
	}
	if out.branch == "" {
		out.branch = branch + "-2"
	}
	for _, t := range tries {
		if t.Branch != out.branch && t.Branch != out.skipped {
			out.left = append(out.left, t.Branch)
		}
	}
	return out
}

const triedGone = "gone"

func triedHolds(ctx context.Context, there git.Repo, b string, t core.StoppedTry, folder bool, owns func(string) bool) string {
	ref := git.Ref("refs/heads/" + b)
	got, err := there.Resolve(git.Urgent(ctx), ref)
	switch {
	case err != nil:
		return "bento couldn't read it"
	case got[ref] == "":
		if folder {
			return "a folder holds it"
		}
		return triedGone
	case folder:
		return "a folder holds it"
	case string(got[ref]) != t.Head:
		return "it has a commit since"
	case !owns(t.Head):
		return "it has a commit not on the agent's branch"
	}
	return ""
}

func (a *App) ownsIn(ctx context.Context, dir string) func(string) bool {
	r := a.gitAt(dir)
	head, err := gitdiff.Head(ctx, r)
	return func(oid string) bool {
		if err != nil || oid == "" {
			return false
		}
		in, ierr := r.IsAncestor(ctx, git.Oid(oid), git.Oid(head))
		return ierr == nil && in
	}
}

func besideFacts(f *core.MoveFacts, p besidePick) {
	f.BesideBranch = p.branch
	f.BesideTried, f.BesideSkipped, f.BesideSkippedWhy, f.BesideLeft = p.tried, p.skipped, p.why, p.left
}
