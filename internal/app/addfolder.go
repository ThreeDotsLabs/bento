package app

import (
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

const (
	folderLookFor    = 10 * time.Second
	agentsLookFor    = 5 * time.Second
	ownHistoryFor    = 2 * time.Second
	signInsLookFor   = 5 * time.Second
	ranFolderLookFor = 500 * time.Millisecond
)

func answersIn[T any](what string, limit time.Duration, read func() T) (T, bool) {
	got := make(chan T, 1)
	crash.Go(what, func() { got <- read() })
	late := time.NewTimer(limit)
	defer late.Stop()
	select {
	case v := <-got:
		return v, true
	case <-late.C:
		var none T
		return none, false
	}
}

func (a *App) onLoopIn(d time.Duration, f func()) {
	time.AfterFunc(d, func() {
		defer crash.Recover("waiting for a moment")
		a.post(f)
	})
}

func (a *App) whenAgentsFoundIn(limit time.Duration, then func()) {
	went := false
	once := func() {
		if !went {
			went = true
			then()
		}
	}
	a.whenAgentsFound(once)
	if !went {
		a.onLoopIn(limit, once)
	}
}

type folderAdd struct {
	at             core.FolderAt
	cmd            core.NewSpace
	repo           string
	second, cloned bool
}

type folderPlaced struct {
	space    core.Space
	worktree core.Worktree
	there    bool
}

func (a *App) addFolder(now time.Time, f folderAdd) (folderPlaced, error) {
	if sp, wt, held := a.folderHeld(f); held {
		a.apply(now, core.OpenWorktree{ID: wt.ID})
		return folderPlaced{space: sp, worktree: wt, there: true}, nil
	}
	f.cmd.Name = a.State.FreeSpaceName(f.cmd.Name, f.repo)
	other := func(u *reportpb.Usage) { u.NewSpace.AddFailed.Other++ }
	if err := a.Dispatch(now, f.cmd); err != nil {
		return folderPlaced{}, analytics.WrapFailure(err, other)
	}
	sp, ok := a.State.SpaceByName(f.cmd.Name)
	if !ok {
		return folderPlaced{}, analytics.NewFailure("the space was not added", other)
	}
	a.countSpaceAdded(sp, f.cloned)
	return folderPlaced{space: sp, worktree: sp.Worktrees[0]}, nil
}

func (a *App) folderHeld(f folderAdd) (core.Space, core.Worktree, bool) {
	sp, wt, held := a.State.FolderHeld(f.at, a.expand)
	if held && f.second && wt.ID == sp.Worktrees[0].ID {
		return core.Space{}, core.Worktree{}, false
	}
	return sp, wt, held
}

func (a *App) inBentoAlready(typed string, at core.FolderAt) error {
	sp, wt, held := a.State.FolderHeld(at, a.expand)
	switch {
	case !held:
		return nil
	case wt.ID == sp.Worktrees[0].ID:
		return fmt.Errorf("%s is already a space: %s", typed, sp.Name)
	}
	return fmt.Errorf("%s is already in bento: the worktree %s of %s", typed, wt.DisplayName(), sp.Name)
}

type folderOnDisk struct {
	core.FolderAt
	Branch string
}

func (a *App) folderForSpace(typed, dir string, makeIt bool) (folderOnDisk, error) {
	type looked struct {
		repo worktree.Repo
		home bool
		err  error
	}
	got, ok := answersIn("reading a folder to add", folderLookFor, func() looked {
		if makeIt {
			if err := a.Files.MkdirAll(dir, 0o755); err != nil {
				return looked{err: errors.New("Couldn't create " + typed + ". " + errWords(pathless(err)))}
			}
		}
		repo, err := a.Worktrees.Inspect(dir)
		return looked{repo: repo, home: err == nil && worktree.IsHome(a.Files, dir, repo.Real), err: err}
	})
	switch {
	case !ok:
		return folderOnDisk{}, folderSilent(typed)
	case errors.Is(got.err, worktree.ErrMissing):
		return folderOnDisk{}, folderNotThere(typed)
	case errors.Is(got.err, worktree.ErrNotFolder):
		return folderOnDisk{}, folderIsFile(typed)
	case got.err != nil:
		return folderOnDisk{}, got.err
	case got.home:
		return folderOnDisk{}, errHomeNoProject
	}
	return folderOnDisk{FolderAt: core.FolderAt{Path: dir, Real: got.repo.Real, Git: got.repo.Git}, Branch: got.repo.Branch}, nil
}

func folderNotThere(typed string) error {
	return analytics.NewFailure(core.FolderMissing(typed), func(u *reportpb.Usage) { u.NewSpace.AddFailed.FolderMissing++ })
}

func folderSilent(typed string) error {
	return analytics.NewFailure(core.FolderSilent(typed), func(u *reportpb.Usage) { u.NewSpace.AddFailed.Other++ })
}

func (a *App) lastRanIn(root string) core.AgentKind {
	var last core.RanFolder
	for _, f := range agent.RanFolders(agent.FolderReading{Files: a.Files, Query: a.sqliteQuery}) {
		p := filepath.Clean(f.Path)
		if !f.At.After(last.At) || p != root && !(core.FolderAt{Path: p}).Under(root) {
			continue
		}
		if p != root {
			if place, ok := a.projectPlace(p); !ok || place != root {
				continue
			}
		}
		last = f
	}
	return last.Agent
}
