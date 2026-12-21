package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

type joinTake struct {
	branch string
	log    func(step string, err error)
	cut    func(step string) bool
}

type joinTook struct {
	n    int
	took bool
	stay core.StayedStay
}

func (a *App) joinTakeCommits(ctx context.Context, s continueSide, src, dst git.Repo, there, head string) (joinTook, error) {
	j := s.join
	stays := func(stay core.StayedStay, n int, err error) (joinTook, error) {
		j.log("not fast-forwarded: the old folder's commits stay in it ("+string(stay.Kind)+")", err)
		return joinTook{n: n, stay: stay}, nil
	}
	j.log("asked: take the old folder's commits into "+s.to, nil)
	h, err := src.Head(ctx)
	if err != nil {
		return stays(core.StayedStay{Kind: core.StayUnread}, 0, err)
	}
	if string(h.Oid) != head {
		return stays(core.StayedStay{Kind: core.StayUnread}, 0, errors.New("its head moved meanwhile"))
	}
	if stay := stayedOnBranch(h, j.branch); stay.Kind != "" {
		return stays(stay, 0, nil)
	}
	in, err := dst.IsAncestor(ctx, git.Oid(there), git.Oid(head))
	switch {
	case errors.Is(err, git.ErrNotFound):
		return stays(core.StayedStay{Kind: core.StayUnread}, 0, err)
	case err != nil:
		return stays(core.StayedStay{Kind: core.StayUnread}, 0, err)
	}
	if !in {
		if back, _ := dst.IsAncestor(ctx, git.Oid(head), git.Oid(there)); back {
			j.log("same: "+s.to+" holds the old folder's commits already", nil)
			return joinTook{}, nil
		}
		return stays(core.StayedStay{Kind: core.StayOwnCommits}, 0, nil)
	}
	n, err := gitdiff.CommitsAhead(ctx, dst, there, head)
	if err != nil {
		return stays(core.StayedStay{Kind: core.StayUnread}, 0, err)
	}
	j.log("sent: "+plural(n, "commit", "commits")+" of the old folder are in "+s.to+"'s repository", nil)
	if j.cut != nil && j.cut("join-sent") {
		return joinTook{}, errMoveCut
	}
	dirty, err := a.dirtyPaths(ctx, s.dst)
	if err != nil {
		return stays(core.StayedStay{Kind: core.StayUnread}, n, err)
	}
	touched, err := dirtyTouched(ctx, dst, there, head, dirty)
	switch {
	case err != nil:
		return stays(core.StayedStay{Kind: core.StayUnread}, n, err)
	case len(touched) > 0:
		return stays(core.StayedStay{Kind: core.StayDirty, Files: touched}, n, nil)
	}
	res := gitdiff.RunUpdate(a.Files, ctx, realOf(dst), gitdiff.Update{Ref: head, How: git.MergeFastForward}, gitHooks(ctx, s.dstSpace, dst, s.dst), func(gitdiff.UpdateStep, time.Time) {})
	if stay := joinRefused(res, head); stay.Kind != "" {
		return stays(stay, n, res.Err)
	}
	j.log("fast-forwarded: "+s.to+" took "+plural(n, "commit", "commits")+" of the old folder", nil)
	if j.cut != nil && j.cut("join-taken") {
		return joinTook{n: n, took: true}, errMoveCut
	}
	return joinTook{n: n, took: true}, nil
}

func dirtyTouched(ctx context.Context, r git.Repo, there, head string, dirty []string) ([]string, error) {
	if len(dirty) == 0 {
		return nil, nil
	}
	changed, err := r.Files(ctx, git.Commit(git.Oid(there)), git.Commit(git.Oid(head)), git.DiffOptions{})
	if err != nil {
		return nil, err
	}
	var touched []string
	for _, c := range changed {
		for _, p := range []string{c.Path, c.OldPath} {
			if p != "" && slices.Contains(dirty, p) && !slices.Contains(touched, p) {
				touched = append(touched, p)
			}
		}
	}
	return touched, nil
}

func joinRefused(res gitdiff.UpdateResult, head string) core.StayedStay {
	switch {
	case res.Err == nil && res.After == head:
		return core.StayedStay{}
	case res.Err == nil:
		return core.StayedStay{Kind: core.StayRefused, Said: "it ended on " + shortOid(res.After)}
	case len(res.InTheWay) > 0:
		return core.StayedStay{Kind: core.StayInTheWay, Files: res.InTheWay}
	case res.Open != "":
		return core.StayedStay{Kind: core.StayOpen, Op: res.Open}
	case len(overwrittenFiles(res.Output)) > 0:
		return core.StayedStay{Kind: core.StayDirty, Files: overwrittenFiles(res.Output)}
	case strings.Contains(res.Output, "Not possible to fast-forward"), strings.Contains(res.Output, "not possible to fast-forward"):
		return core.StayedStay{Kind: core.StayOwnCommits}
	}
	said := strings.TrimSpace(res.Output)
	if i := strings.IndexByte(said, '\n'); i >= 0 {
		said = said[:i]
	}
	if said == "" && res.Err != nil {
		said = res.Err.Error()
	}
	return core.StayedStay{Kind: core.StayRefused, Said: said}
}
