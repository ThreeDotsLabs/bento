package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

type updateChecker interface {
	MergeTree(ctx context.Context, ours, theirs git.Oid) (git.Oid, []string, error)
	RebaseCheck(ctx context.Context, c git.RebaseCheck) (git.RebaseVerdict, error)
}

func (a *App) checkerAt(dir string) updateChecker {
	r, err := a.gitRepo(dir)
	if err != nil {
		return git.Broken(err)
	}
	if c, ok := r.(updateChecker); ok {
		return c
	}
	return realOf(r)
}

type standing struct {
	f           core.Freshness
	branch      string
	head, refAt string
	err         error
}

func (a *App) readStanding(ctx context.Context, spID core.ID, wt core.Worktree, at core.Place, dir, chosen string, merged map[string]forge.MergedPR, fetchedAt time.Time, fetchErr string) standing {
	base := chosen
	if base == "" {
		base = worktree.DefaultBranch(a.gitAt(dir))
		a.defaults.keep(spID, base)
	}
	r := a.gitAt(dir)
	branch := wt.Branch
	h, err := r.Head(ctx)
	if err == nil && h.Branch != "" {
		branch = h.Branch
	}
	pr, hasPR := merged[branch]
	f := core.Freshness{Known: true, Base: base, IsBase: branch == base, FetchedAt: fetchedAt, FetchErr: fetchErr}
	if err == nil {
		if s := gitdiff.StoppedOf(h); s.Stops() {
			f.Open, f.OpenWhy = s.What, s.Refusal(branch)
		}
		f.StackNote = gitdiff.StackNoteNow(ctx, a.Files, r, h, stackLockAlive(at))
	}
	var g gitdiff.Freshness
	if err == nil {
		g, err = gitdiff.ReadFreshness(ctx, r, h.Oid, branch, base, pushTarget(wt, branch))
	}
	if errors.Is(err, git.ErrNoCommits) {
		ref := git.Ref(gitdiff.Origin(base).Ref())
		if got, rerr := r.Resolve(ctx, ref); rerr == nil && got[ref] == "" {
			f.NoCommits = true
			return standing{f: f, branch: branch, err: err}
		}
	}
	if err != nil {
		f.Err = upperFirst(gitWhy("", err))
		return standing{f: f, branch: branch, err: err}
	}
	f.Ref = shortRef(g.Main)
	f.Ahead, f.Behind, f.Contained, f.OwnCommits = g.Ahead, g.Behind, g.Contained, g.OwnCommits
	f.Pushed, f.PushedHead, f.PushedAhead, f.PushedAt = g.Pushed, g.PushedHead, g.PushedAhead, g.PushedAt
	if g.Ahead > 0 && g.Behind > 0 {
		f.OwnMerges, _ = gitdiff.HasMerges(ctx, r, g.Main, g.Head)
	}
	if g.Behind > 0 {
		if commits, err := gitdiff.Log(ctx, r, g.Head, g.Main); err == nil && len(commits) > 0 {
			f.OldestMissing = commits[len(commits)-1].When
		}
	}
	if !f.IsBase && branch != "" {
		f.Landing = readLanding(ctx, r, g, base)
	}
	if hasPR && !f.IsBase {
		f.PR = &core.MergedPR{Number: pr.Number, Title: pr.Title, MergedAt: pr.MergedAt, By: pr.MergedBy, URL: pr.URL,
			HeadMatches: pr.HeadOID != "" && (g.Head == pr.HeadOID || slices.Contains(pr.Commits, g.Head) || gitdiff.IsAncestor(ctx, r, g.Head, pr.HeadOID))}
	}
	return standing{f: f, branch: branch, head: g.Head, refAt: g.MainAt}
}

func readLanding(ctx context.Context, r git.Repo, g gitdiff.Freshness, base string) *core.Landing {
	local := "refs/heads/" + base
	if g.Main == local {
		return &core.Landing{Arrive: g.Ahead, Lacks: g.Behind}
	}
	arrive, err := gitdiff.CommitsAhead(ctx, r, local, g.Head)
	if err != nil {
		return nil
	}
	lacks, err := gitdiff.CommitsAhead(ctx, r, g.Head, local)
	if err != nil {
		return nil
	}
	return &core.Landing{Arrive: arrive, Lacks: lacks}
}

func checkDue(f core.Freshness) bool {
	return f.Open == "" && f.Ahead > 0 && f.Behind > 0 && (f.UpdateMerges() || len(f.Uncommitted) == 0)
}

func (a *App) readUncommitted(ctx context.Context, dir string, st *standing) {
	f := &st.f
	if st.err != nil || f.Open != "" || f.Ahead == 0 || f.Behind == 0 || f.UpdateMerges() {
		return
	}
	f.Uncommitted = nil
	ch, err := gitdiff.Status(ctx, a.gitAt(dir))
	if err != nil {
		return
	}
	for _, file := range ch.Files {
		if file.Kind != gitdiff.Untracked {
			f.Uncommitted = append(f.Uncommitted, file.Path)
		}
	}
	slices.Sort(f.Uncommitted)
}

func checkKey(st standing) string {
	how := "rebase"
	if st.f.UpdateMerges() {
		how = "merge"
	}
	return strings.Join(append([]string{st.head, st.refAt, how}, st.f.Uncommitted...), "\x00")
}

func (a *App) checkUpdate(ctx context.Context, dir string, st standing) *core.PullCheck {
	c := a.checkerAt(dir)
	if st.f.UpdateMerges() {
		_, conflicts, err := c.MergeTree(ctx, git.Oid(st.head), git.Oid(st.refAt))
		return checkVerdict(st.refAt, conflicts, err)
	}
	v, err := c.RebaseCheck(ctx, git.RebaseCheck{Onto: git.Oid(st.refAt), Upstream: git.Oid(st.refAt), Tip: git.Oid(st.head)})
	return checkVerdict(st.refAt, v.Conflicts, err)
}

func (a *App) checkOnto(ctx context.Context, dir, onto, tip string) *core.PullCheck {
	c := a.checkerAt(dir)
	if merges, err := gitdiff.HasMerges(ctx, a.gitAt(dir), onto, tip); err == nil && merges {
		_, conflicts, err := c.MergeTree(ctx, git.Oid(tip), git.Oid(onto))
		return checkVerdict(onto, conflicts, err)
	}
	v, err := c.RebaseCheck(ctx, git.RebaseCheck{Onto: git.Oid(onto), Upstream: git.Oid(onto), Tip: git.Oid(tip)})
	return checkVerdict(onto, v.Conflicts, err)
}

func checkVerdict(onto string, conflicts []string, err error) *core.PullCheck {
	var old *git.NoReplayError
	switch {
	case errors.As(err, &old):
		return &core.PullCheck{Verdict: core.PullUnchecked, Why: errLine(err), Git: old.Version, Onto: onto}
	case errors.Is(err, git.ErrNoReplay):
		return &core.PullCheck{Verdict: core.PullUnchecked, Why: errLine(err), Onto: onto}
	case err != nil:
		return &core.PullCheck{Verdict: core.PullFailed, Why: gitSaid("", err), Onto: onto}
	case len(conflicts) > 0:
		return &core.PullCheck{Verdict: core.PullConflicts, Files: conflicts, Onto: onto}
	}
	return &core.PullCheck{Verdict: core.PullClean, Onto: onto}
}

func (a *App) freshStanding(ctx context.Context, spID core.ID, wt core.Worktree, at core.Place, dir string) standing {
	st := a.readStanding(ctx, spID, wt, at, dir, wt.PR.Branch.BaseBranch(), nil, time.Time{}, "")
	a.readUncommitted(ctx, dir, &st)
	if st.err == nil && checkDue(st.f) {
		st.f.Check = a.checkUpdate(ctx, dir, st)
	}
	return st
}
