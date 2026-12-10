package app

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

func (a *App) renameUnnamed(now time.Time, id core.ID, prompt string) {
	sp, wt, ok := a.worktreeOf(id)
	if !ok || !wt.Unnamed || a.renaming[id] {
		return
	}
	old := wt.Branch
	taken := map[string]bool{}
	for _, w := range sp.Worktrees {
		taken[w.Branch] = true
	}
	if core.BranchFromTask(prompt, nil) == core.BranchFromTask("", nil) {
		a.apply(now, core.RenameUnnamed{ID: id})
		return
	}
	if a.renaming == nil {
		a.renaming = map[core.ID]bool{}
	}
	a.renaming[id] = true
	r := a.gitAt(expandHome(a.Files, wt.Path))
	a.background(func() {
		ctx := git.Urgent(context.Background())
		name, why := "", ""
		switch {
		case pushedAnywhere(ctx, r, old):
			why = "pushed already"
		default:
			name = core.BranchFromTask(prompt, func(b string) bool {
				return taken[b] || b != old && branchThere(ctx, r, b)
			})
			if err := r.RenameBranch(ctx, old, name); err != nil {
				name, why = "", err.Error()
			}
		}
		a.post(func() {
			delete(a.renaming, id)
			if why != "" {
				slog.Info("placeholder branch kept", "branch", old, "why", said.Why(why))
			}
			a.apply(a.now(), core.RenameUnnamed{ID: id, Branch: name})
		})
	})
}

func pushedAnywhere(ctx context.Context, r git.Repo, branch string) bool {
	refs, err := r.Refs(ctx, "refs/remotes/")
	if err != nil {
		return true
	}
	for _, ref := range refs {
		if strings.HasSuffix(string(ref.Name), "/"+branch) {
			return true
		}
	}
	return false
}

func branchThere(ctx context.Context, r git.Repo, branch string) bool {
	refs, err := r.Refs(ctx, "refs/heads/"+branch)
	return err == nil && len(refs) > 0
}
