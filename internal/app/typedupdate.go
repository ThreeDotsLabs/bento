package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

type typedUpdate struct {
	dir       string
	how       git.MergeHow
	ref       string
	fetch     *gitdiff.Target
	wt        core.ID
	retry     core.Command
	autostash bool
	forkPoint bool
}

func (u typedUpdate) opts() git.UpdateOpts {
	return git.UpdateOpts{Autostash: u.autostash, ForkPoint: u.forkPoint}
}

func (u typedUpdate) line() string { return git.UpdateLine(u.how, u.ref, u.opts()) }

func (u typedUpdate) title() string {
	words := []string{"git"}
	for i, args := 0, git.UpdateArgs(u.how, u.ref, u.opts()); i < len(args); i++ {
		switch args[i] {
		case "-c":
			i++
		case "--end-of-options", "--no-overwrite-ignore", "--no-edit", "--fork-point":
		default:
			words = append(words, args[i])
		}
	}
	return strings.Join(words, " ")
}

func (a *App) lookThenType(u typedUpdate, typed func(now time.Time, title, line string), refused func(now time.Time, err error)) {
	if u.fetch != nil && u.wt != "" {
		t := *u.fetch
		line := git.FetchLine(t.Remote, "refs/heads/"+t.Branch, t.Ref())
		a.openTaskTab(a.now(), core.NewTab{WorktreeID: u.wt, Kind: core.PaneTask, Title: "git fetch " + t.Remote + " " + t.Branch, Command: line, Background: true}, func(now time.Time, closeTab func()) {
			closeTab()
			u.fetch = nil
			a.lookThenType(u, typed, refused)
		}, func(now time.Time) {
			a.apply(now, core.AddNotice{Notice: core.Notice{WorktreeID: u.wt, Kind: core.UpdateKind,
				Title: "git couldn't fetch " + t.Remote + ": its words are in the tab", Retry: u.retry}})
		})
		return
	}
	a.background(func() {
		ctx := context.Background()
		r := a.gitAt(u.dir)
		var err error
		if u.fetch != nil {
			err = gitdiff.FetchBranch(ctx, r, *u.fetch)
		}
		if err == nil {
			u.how = gitdiff.RebaseRunsAs(ctx, r, u.ref, u.how)
			err = a.lookBefore(ctx, r, u.ref, u.how)
		}
		if err == nil && a.lookBeforeUpdate == nil {
			u.how = gitdiff.MergeRunsAs(ctx, r, u.ref, u.how)
		}
		a.post(func() {
			now := a.now()
			if err != nil {
				refused(now, err)
				return
			}
			typed(now, u.title(), u.line())
		})
	})
}

func (a *App) typedRefusedRow(wtID core.ID, u typedUpdate, err error) rowResult {
	var way *gitdiff.InTheWayError
	if errors.As(err, &way) {
		return rowResult{Err: errors.New(ignoredInTheWayFact(way.Paths, way.Own, a.worktreeName(wtID), a.placeNameOf(wtID), u.ref, way.Branch)), NoRetry: true,
			RetryWhy: sameFilesWhy(len(way.Paths))}
	}
	return rowResult{Err: errors.New("bento couldn't read " + a.worktreeName(wtID) + " before updating it from " + u.ref + ": " + errWords(err))}
}

func (a *App) typedRefusedNotice(wtID core.ID, u typedUpdate, err error) core.Notice {
	var way *gitdiff.InTheWayError
	if errors.As(err, &way) {
		return core.Notice{WorktreeID: wtID, Kind: core.UpdateKind, Title: "Nothing was updated",
			Body: ignoredInTheWayWords(way.Paths, way.Own, a.worktreeName(wtID), a.placeNameOf(wtID), u.ref, way.Branch, "update again")}
	}
	return core.Notice{WorktreeID: wtID, Kind: core.UpdateKind, Title: "Nothing was updated",
		Body: "bento couldn't read " + a.worktreeName(wtID) + " before updating it from " + u.ref + ": " + errWords(err)}
}

func (a *App) lookBefore(ctx context.Context, r git.Repo, ref string, how git.MergeHow) error {
	if a.lookBeforeUpdate != nil {
		return a.lookBeforeUpdate(ctx, r, ref, how)
	}
	return gitdiff.LookBeforeUpdate(ctx, r, ref, how)
}
