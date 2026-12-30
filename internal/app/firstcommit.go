package app

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

const firstPushCommits = 200

const ignoredShown = 5

func (a *App) firstCommitFacts(ctx context.Context, s shipSeen) []core.RowFact {
	facts := []core.RowFact{{Kind: core.FactFirstCommit, Text: "The first commit of " + s.sp.Name}}
	ignored, err := a.ignoredOf(ctx, s.dir)
	if err != nil || len(ignored) == 0 {
		return facts
	}
	names := strings.Join(ignored[:min(len(ignored), ignoredShown)], ", ")
	if more := len(ignored) - ignoredShown; more > 0 {
		names += " and " + plural(more, "other", "others")
	}
	return append(facts, core.RowFact{Kind: core.FactIgnored, Text: "Left out by .gitignore: " + names})
}

func (a *App) firstBranchReads(net context.Context, s shipSeen, args shipArgs, r *shipRead) error {
	mine := core.IsShipCaller(s.caller)
	if r.head == "" {
		if has, _ := a.remoteHasBranch(net, r, s.target.Remote, s.target.Branch, r.base); has {
			why := core.CommitsOnlyThere(s.sp.Name, s.target.Remote)
			if !mine {
				return errors.New(why)
			}
			r.cannotNow, r.cannotShort = true, "needs "+s.target.Remote+"'s commits"
			if args.Push != nil {
				r.cannotPush = why
			}
			if args.OpenPR != nil {
				r.cannotPR = why
			}
			return nil
		}
	}
	if args.OpenPR == nil {
		return nil
	}
	into := a.baseRemote(s.dir, r.baseRepo)
	base := cmp.Or(strings.TrimSpace(args.OpenPR.Base), r.base)
	has, known := a.remoteHasBranch(net, r, into, base, s.target.Branch)
	var why string
	switch {
	case known && !has:
		why = core.NoBranchToGoInto(a.spaceWords(s.sp.ID).PR, into)
	case r.head != "" || r.cannotPR != "":
		return nil
	case has:
		why = core.CommitsOnlyThere(s.sp.Name, into)
	default:
		why = core.BranchesUnknown(a.spaceWords(s.sp.ID).PR, into)
		r.cannotNow = true
	}
	if !mine {
		return errors.New(why + " Propose open_pr once the push ran")
	}
	if r.cannotPR = why; r.cannotPush == "" {
		r.cannotShort = ""
	}
	return nil
}

func (a *App) firstPushReads(ctx, net context.Context, args shipArgs, r *shipRead) {
	if args.Push == nil || r.cannotPush != "" || r.head == "" || r.remoteHead != "" || r.baseRef != r.branch {
		return
	}
	if has, known := a.remoteHasBranch(net, r, r.target.Remote, r.target.Branch); has || !known {
		return
	}
	all, err := gitdiff.FirstCommits(ctx, r.git, r.head, firstPushCommits+1)
	if err != nil || len(all) > firstPushCommits {
		return
	}
	r.commits, r.baseRef = all, ""
}

func (a *App) remoteHasBranch(net context.Context, r *shipRead, remote string, named ...string) (has, known bool) {
	refs, err := r.git.Refs(context.WithoutCancel(net), "refs/remotes/"+remote+"/")
	if err == nil && len(refs) > 0 {
		return true, true
	}
	for _, b := range slices.Compact(named) {
		tip, err := r.git.RemoteHead(net, remote, b)
		if err != nil {
			return false, false
		}
		if tip != "" {
			return true, true
		}
	}
	return false, true
}
