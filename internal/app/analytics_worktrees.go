package app

import (
	"context"
	"errors"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

func (a *App) endedFor(actor analytics.Actor, err error) {
	a.Analytics.Error(analytics.WithActor(context.Background(), actor), err)
}

func byTool(actor analytics.Actor) bool {
	return actor == analytics.Agents || actor == analytics.Concierge
}

func createFailure(err error, res worktree.CreateResult) error {
	if f, ok := analytics.FailureOf(res.Err); ok {
		return analytics.WrapFailure(err, f.Count)
	}
	low := strings.ToLower(res.Output)
	switch {
	case errors.Is(res.Err, git.ErrDiskFull):
		return analytics.WrapFailure(err, func(u *reportpb.Usage) { u.Worktrees.CreateFailed.DiskFull++ })
	case errors.Is(res.Err, git.ErrNotFound), strings.Contains(low, "invalid reference"):
		return analytics.WrapFailure(err, func(u *reportpb.Usage) { u.Worktrees.CreateFailed.BaseMissing++ })
	case strings.Contains(low, "already exists"), strings.Contains(low, "already checked out"), strings.Contains(low, "already used by worktree"):
		return analytics.WrapFailure(err, func(u *reportpb.Usage) { u.Worktrees.CreateFailed.BranchExists++ })
	}
	return analytics.WrapFailure(err, func(u *reportpb.Usage) { u.Worktrees.CreateFailed.Other++ })
}

var updates = map[core.UpdateHow]func(*reportpb.Usage){
	core.UpdateMerge:         func(u *reportpb.Usage) { u.Worktrees.UpdatedFromMain.Merge++ },
	core.UpdateRebase:        func(u *reportpb.Usage) { u.Worktrees.UpdatedFromMain.Rebase++ },
	core.UpdatePull:          func(u *reportpb.Usage) { u.Worktrees.UpdatedFromMain.FastForward++ },
	core.UpdateFastForward:   func(u *reportpb.Usage) { u.Worktrees.UpdatedFromMain.FastForward++ },
	core.UpdatePullBranch:    func(u *reportpb.Usage) { u.Worktrees.BranchPull.Ok++ },
	core.UpdateMergeIntoBase: func(u *reportpb.Usage) { u.Worktrees.BaseFastForwarded++ },
}

func worktreeUpdateFailed(f updateFacts, res gitdiff.UpdateResult) func(*reportpb.Usage) {
	var dirty *git.DirtyError
	switch {
	case f.how == core.UpdatePullBranch:
		return func(u *reportpb.Usage) { u.Worktrees.BranchPull.Failed++ }
	case len(res.Conflicts) > 0:
		return func(u *reportpb.Usage) { u.Worktrees.UpdateFromMainFailed.Conflicts++ }
	case f.how == core.UpdatePull && res.Own > 0 && res.Incoming > 0, f.how == core.UpdateMergeIntoBase && res.Own > 0:
		return func(u *reportpb.Usage) { u.Worktrees.UpdateFromMainFailed.NotFastForward++ }
	case errors.As(res.Err, &dirty), f.how == core.UpdateMergeIntoBase && len(overwrittenFiles(res.Output)) > 0:
		return func(u *reportpb.Usage) { u.Worktrees.UpdateFromMainFailed.UncommittedChanges++ }
	}
	return func(u *reportpb.Usage) { u.Worktrees.UpdateFromMainFailed.Other++ }
}

func mainFetchFailed(err error) func(*reportpb.Usage) {
	switch {
	case errors.Is(err, git.ErrNetwork):
		return func(u *reportpb.Usage) { u.Worktrees.MainFetchFailed.OriginUnreachable++ }
	case errors.Is(err, git.ErrAuth):
		return func(u *reportpb.Usage) { u.Worktrees.MainFetchFailed.SignInRefused++ }
	}
	return func(u *reportpb.Usage) { u.Worktrees.MainFetchFailed.Other++ }
}

func (a *App) countLinkStart(card core.ApprovalCard, it core.ApprovalItem, r rowResult) {
	if !startsFromLink(card) || r.Cancelled {
		return
	}
	actor := callerActor(card.Caller)
	switch {
	case r.Err != nil:
		a.Analytics.CountBy(actor, func(u *reportpb.Usage) { u.Worktrees.WorkFromLink.Failed++ })
	case fromLink(it):
		a.Analytics.CountBy(actor, func(u *reportpb.Usage) { u.Worktrees.WorkFromLink.Started++ })
	}
}

func fromLink(it core.ApprovalItem) bool {
	return it.Kind == core.KindCreateWorktree && it.Param(core.ParamLink) != ""
}

func startsFromLink(card core.ApprovalCard) bool {
	for _, it := range card.Items {
		if fromLink(it) {
			return true
		}
	}
	return false
}
