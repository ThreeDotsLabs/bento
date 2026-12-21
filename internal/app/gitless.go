package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/inspect"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

func (a *App) noGitIn(spaceID core.ID) bool {
	sp, ok := a.State.Space(spaceID)
	return ok && sp.NoGit
}

func (a *App) noGitAt(wt core.ID) bool { return !a.State.GitOf(wt) }

func (a *App) decideGit(now time.Time, spaceID core.ID) {
	sp, ok := a.State.Space(spaceID)
	if !ok || sp.Path == "" || sp.NoGit {
		return
	}
	dir := expandHome(a.Files, sp.Path)
	if !worktree.GitAt(a.Files, dir) {
		a.apply(now, core.SetSpaceGit{SpaceID: spaceID, Git: false})
		return
	}
	g, tool := a.gitAt(dir), a.Worktrees
	a.deciding.Add(1)
	a.background(func() {
		root := worktree.IsRoot(a.Files, g, dir)
		var list []worktree.Info
		var err error
		if root {
			list, err = tool.List(dir)
			a.defaults.keep(spaceID, tool.DefaultBranch(dir))
		}
		a.post(func() {
			defer a.deciding.Add(-1)
			now := a.now()
			if _, ok := a.State.Space(spaceID); !ok {
				return
			}
			switch {
			case !root:
				a.apply(now, core.SetSpaceGit{SpaceID: spaceID, Git: false})
			case err == nil:
				a.reconcileWorktrees(now, spaceID, list, "")
			}
		})
	})
}

func (a *App) gitlessTool(caller concierge.Caller, t concierge.Tool, raw json.RawMessage) error {
	if !t.Git {
		return nil
	}
	sc := a.scopeOf(caller.ID)
	var args struct {
		Space    string `json:"space"`
		Worktree string `json:"worktree"`
		Repo     string `json:"repo"`
		Items    []struct {
			Space    string `json:"space"`
			Worktree string `json:"worktree"`
		} `json:"items"`
	}
	_ = json.Unmarshal(raw, &args)
	var spaces []core.Space
	named := false
	look := func(space, wt string) {
		if space = strings.TrimSpace(space); space != "" {
			named = true
			if sp, err := a.findSpace(sc, space); err == nil {
				spaces = append(spaces, sp)
			}
		}
		if wt = strings.TrimSpace(wt); wt != "" {
			named = true
			if sp, _, err := a.findWorktree(sc, wt); err == nil {
				spaces = append(spaces, sp)
			}
		}
	}
	look(args.Space, args.Worktree)
	for _, it := range args.Items {
		look(it.Space, it.Worktree)
	}
	if !named && strings.TrimSpace(args.Repo) == "" {
		if sp, _, _, ok := a.State.Pane(caller.ID); ok {
			spaces = append(spaces, sp)
		}
	}
	for _, sp := range spaces {
		if sp.NoGit {
			return errors.New(core.NoGitWhy(sp.Name))
		}
	}
	return nil
}

func (a *App) gitFactsOf(sp core.Space, dir string) (sandbox.GitFacts, error) {
	if sp.NoGit {
		return sandbox.GitFacts{}, nil
	}
	r, err := a.gitRepo(dir)
	if err != nil {
		return sandbox.GitFacts{}, notAWorktree(dir, err)
	}
	g, err := inspect.GitOf(context.Background(), a.Files, dir, r)
	if err != nil {
		return g, notAWorktree(dir, err)
	}
	return inspect.AgentReads(a.Files, g, agent.MainCheckoutReads()), nil
}
