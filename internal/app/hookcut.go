package app

import (
	"context"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

type cutHookRepo struct {
	dir   string
	place string
}

func (a *App) sayCutHooks() {
	var repos []cutHookRepo
	for _, sp := range a.State.Spaces {
		seen := map[core.ID]bool{}
		for _, wt := range sp.Worktrees {
			if seen[wt.RemEnv] {
				continue
			}
			seen[wt.RemEnv] = true
			repos = append(repos, cutHookRepo{dir: expandHome(a.Files, wt.Path), place: a.State.WorktreePlace(wt).Name})
		}
	}
	if len(repos) == 0 {
		return
	}
	tool := a.Worktrees
	a.background(func() {
		for _, r := range repos {
			cut, err := tool.TakeCutHooks(context.Background(), r.dir)
			if err != nil || len(cut) == 0 {
				continue
			}
			a.post(func() {
				for _, h := range cut {
					a.apply(a.now(), core.AddNotice{Notice: cutHookNotice(h, r.place)})
				}
			})
		}
	})
}

func cutHookNotice(h worktree.HookCut, place string) core.Notice {
	what := "what it sets up may be missing. Run it again there if it is needed."
	if h.Kind == "on-remove" {
		what = "what it cleans up may be left."
	}
	return core.Notice{
		Title: "bento quit while " + h.Branch + "'s " + h.Kind + " script ran",
		Body:  h.Script + " was stopped part-way in " + h.Path + " on " + place + ": " + what,
	}
}
