package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

type newBranch struct {
	name, from, remoteHead string
	pushesTo               string
	here, there            []core.PushChoice
}

func (a *App) newBranchReads(ctx context.Context, s shipSeen, args shipArgs, r *shipRead) error {
	if r.head == "" {
		return nil
	}
	opens := args.OpenPR != nil && (r.cannotPR == "" || r.cannotNow)
	detached := r.branch == core.DetachedHead
	if r.branch == "" || !opens && !(detached && args.Push != nil && (r.cannotPush == "" || r.cannotNow)) {
		return nil
	}
	n := newBranch{from: r.branch}
	base := r.base
	if args.OpenPR != nil {
		n.name, base = strings.TrimSpace(args.OpenPR.NewBranch), cmp.Or(strings.TrimSpace(args.OpenPR.Base), r.base)
	}
	if !detached && r.headRepo.ID != r.baseRepo.ID || !detached && !strings.EqualFold(r.headRepo.Name, r.baseRepo.Name) {
		return nil
	}
	if !detached && s.branchRow == nil && r.branch != base {
		if s.target.Branch == base {
			return errors.New(core.OwnBaseWhy(base) + " Push this worktree's branch to a branch of its own, then open the pull request from it")
		}
		return nil
	}
	switch {
	case s.branchRow != nil:
		n.pushesTo = s.branchRow.Step.PushesTo
	case s.target.Branch != r.branch:
		n.pushesTo = s.target.Branch
	}
	switch {
	case s.branchRow != nil:
		n.name = cmp.Or(n.name, s.branchRow.Param(core.ParamNewBranch))
	case n.name == "" && s.target.Branch != r.branch:
		n.name = s.target.Branch
	}
	if n.name == "" {
		n.name = core.BranchFromTask(s.work, branchTaken(ctx, r.git, s.branches))
	} else if s.branchRow == nil || n.name != s.branchRow.Param(core.ParamNewBranch) {
		why := newBranchWhy(ctx, r.git, n.name)
		if why == "" && n.name != n.pushesTo {
			why = onRemoteWhy(ctx, r.git, n.name)
		}
		if why != "" && core.IsShipCaller(s.caller) {
			return errors.New(why)
		}
		if why != "" {
			return errors.New("new_branch: " + why)
		}
	}
	n.remoteHead = gitdiff.Target{Remote: s.target.Remote, Branch: n.from}.Head(ctx, r.git)
	r.newBranch = &n
	return nil
}

func newBranchRow(wt core.Worktree, r shipRead) core.ApprovalItem {
	n := r.newBranch
	detail := "from " + n.from
	if n.from == core.DetachedHead {
		detail = "from commit " + short(r.head)
	}
	return core.ApprovalItem{Ref: core.RefBranch, Kind: core.KindNewBranch, Verb: core.KindNewBranch.Verb(1), Title: core.NewBranchTitle(n.name),
		Detail:   detail,
		Params:   map[string]string{core.ParamNewBranch: n.name},
		Editable: []string{core.ParamNewBranch},
		Step: &core.ShipStep{Worktree: wt.ID, Sha: r.head, From: n.from, RemoteHead: n.remoteHead, PushesTo: n.pushesTo, Target: core.PushTarget{Remote: r.target.Remote, Branch: r.target.Branch},
			Targets: n.here, NewTargets: n.there}}
}

func branchRowOf(card core.ApprovalCard) *core.ApprovalItem {
	for _, it := range slices.Concat(card.Next, card.Items) {
		if it.Kind == core.KindNewBranch && it.Step != nil && it.Result == core.ResultPending {
			return &it
		}
	}
	return nil
}

func branchTaken(ctx context.Context, r git.Repo, branches []string) func(string) bool {
	return func(b string) bool {
		return slices.Contains(branches, b) || branchThere(ctx, r, b) || pushedAnywhere(ctx, r, b)
	}
}

func newBranchWhy(ctx context.Context, r git.Repo, name string) string {
	switch {
	case name == "":
		return "The new branch needs a name."
	case !git.ValidBranchName(name):
		return name + " can't be a branch's name."
	case branchThere(ctx, r, name):
		return "A branch named " + name + " already exists."
	}
	return ""
}

func onRemoteWhy(ctx context.Context, r git.Repo, name string) string {
	refs, err := r.Refs(ctx, "refs/remotes/")
	if err != nil {
		return ""
	}
	for _, ref := range refs {
		remote, branch, ok := strings.Cut(strings.TrimPrefix(string(ref.Name), "refs/remotes/"), "/")
		if ok && branch == name {
			return "A branch named " + name + " already exists on " + remote + "."
		}
	}
	return ""
}

func (a *App) workOf(wt core.Worktree, message string) string {
	if m := firstLine(message); m != "" {
		return m
	}
	work, at := "", time.Time{}
	for _, ag := range a.State.Agents {
		if ag.WorktreeID == wt.ID && (work == "" || ag.TurnAt.After(at)) {
			if title := a.State.AgentTitle(ag.ID); title != ag.Name {
				work, at = title, ag.TurnAt
			}
		}
	}
	return work
}

func branchesOf(sp core.Space) []string {
	var out []string
	for i := range sp.Worktrees {
		out = append(out, sp.Worktrees[i].Branch)
	}
	return out
}

func (a *App) shipNewBranch(wt core.Worktree, it core.ApprovalItem, done rowDone) {
	name := strings.TrimSpace(it.Param(core.ParamNewBranch))
	g := a.gitAt(expandHome(a.Files, wt.Path))
	sp, _, _ := a.worktreeOf(wt.ID)
	branches := branchesOf(sp)
	actor := a.actor
	a.background(func() {
		err := makeBranchHere(context.Background(), g, name, branches)
		a.post(func() {
			defer a.acting(actor)()
			if err != nil {
				done.onErr(err)
				return
			}
			a.apply(a.now(), core.SetWorktreeBranch{ID: wt.ID, Branch: name})
			a.readOutgoing(wt.ID)
			a.readFreshness(wt.ID)
			done(rowResult{Out: map[string]string{"new_branch": name}, Note: "made " + name})
		})
	})
}

func makeBranchHere(ctx context.Context, g git.Repo, name string, branches []string) error {
	h, err := g.Head(ctx)
	if err != nil {
		return gitRowFailed("Could not read the worktree's branch", err)
	}
	if h.Branch == name {
		return nil
	}
	if !git.ValidBranchName(name) {
		return errors.New(newBranchWhy(ctx, g, name))
	}
	on, ok := g.(interface {
		SetHeadBranch(ctx context.Context, branch, reason string) error
	})
	if !ok {
		return fmt.Errorf("the repository is %T, which can't change branches", g)
	}
	ref := git.Ref("refs/heads/" + name)
	refs, err := g.Refs(ctx, string(ref))
	if err != nil {
		return gitRowFailed("Could not read the repository's branches", err)
	}
	made := !slices.Contains(branches, name) && slices.ContainsFunc(refs, func(x git.RefInfo) bool { return x.Name == ref && x.Oid == h.Oid })
	if !made {
		if branchThere(ctx, g, name) {
			return stepError{err: errors.New("A branch named " + name + " already exists."), stageAgain: "open_pr with another new_branch"}
		}
		if err := g.UpdateRef(ctx, ref, h.Oid, "", "bento: a branch for this work"); err != nil {
			return gitRowFailed("Could not make "+name, err)
		}
	}
	if err := on.SetHeadBranch(ctx, name, "bento: onto the branch for this work"); err != nil {
		if !made {
			_ = g.UpdateRef(context.WithoutCancel(ctx), ref, "", h.Oid, "bento: the worktree did not go onto it")
		}
		return gitRowFailed("Could not go onto "+name, err)
	}
	return nil
}

func (a *App) newBranchFollows(card core.ApprovalCard, wt core.Worktree, subject string) {
	if _, follows := followingBranch(card); !follows || subject == "" {
		return
	}
	sp, _, _ := a.worktreeOf(wt.ID)
	branches, g := branchesOf(sp), a.gitAt(expandHome(a.Files, wt.Path))
	a.background(func() {
		name := core.BranchFromTask(subject, branchTaken(context.Background(), g, branches))
		a.post(func() {
			card, _ := a.State.Card(card.ID)
			commit, _ := card.ItemByRef(core.RefCommit)
			cur, follows := followingBranch(card)
			if !follows || firstLine(commit.CommitMessage()) != subject {
				return
			}
			_ = a.Dispatch(a.now(), core.NameNewBranch{CardID: card.ID, Was: cur, Name: name})
		})
	})
}

func followingBranch(card core.ApprovalCard) (string, bool) {
	row, ok := card.ItemByRef(core.RefBranch)
	if !ok {
		return "", false
	}
	cur := row.Param(core.ParamNewBranch)
	_, named := row.Proposed[core.ParamNewBranch]
	return cur, !named && (row.Step == nil || cur != row.Step.PushesTo)
}

func (a *App) describeNewBranch(now time.Time, card core.ApprovalCard, it core.ApprovalItem) {
	d := core.DescribeApprovalItem{CardID: card.ID, ItemID: it.ID, Title: it.Title, Detail: it.Detail}
	name := it.Param(core.ParamNewBranch)
	_, wt, ok := a.worktreeOf(it.Step.Worktree)
	if !ok {
		return
	}
	if name != "" && git.ValidBranchName(name) {
		a.apply(now, d)
		g := a.gitAt(expandHome(a.Files, wt.Path))
		a.background(func() {
			why := newBranchWhy(context.Background(), g, name)
			if why == "" && name != it.Step.PushesTo {
				why = onRemoteWhy(context.Background(), g, name)
			}
			a.post(func() {
				card, ok := a.State.Card(card.ID)
				if !ok || !card.Open() || why == "" {
					return
				}
				if now, ok := card.Item(it.ID); ok && now.Param(core.ParamNewBranch) == name {
					d.Title, d.Problem = now.Title, why
					a.apply(a.now(), d)
				}
			})
		})
		return
	}
	d.Problem = newBranchWhy(context.Background(), nil, name)
	a.apply(now, d)
}
