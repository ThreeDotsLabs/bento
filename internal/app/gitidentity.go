package app

import (
	"context"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/gitcmd"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/git"
)

func (a *App) commitsAs(ctx context.Context, g git.Facts, dir string) (string, error) {
	c, err := g.Config(ctx)
	if err != nil {
		return "", err
	}
	return git.CommitsAs(gitcmd.CommitEnv(a.Files, dir, a.commitEnv()), c), nil
}

func (a *App) saveGitIdentity(now time.Time, ev core.SaveGitIdentityRequested) {
	dir, ok := a.worktreeDir(ev.WorktreeID)
	if !ok {
		a.apply(now, core.GitIdentityNotSaved{WorktreeID: ev.WorktreeID, Why: "The worktree's folder is gone."})
		return
	}
	g := a.gitAt(dir)
	a.background(func() {
		ctx := git.Urgent(context.Background())
		err := g.SaveIdentity(ctx, ev.Name, ev.Email)
		who := ""
		if err == nil {
			who, err = a.commitsAs(ctx, g, dir)
		}
		a.post(func() {
			switch {
			case err != nil:
				a.apply(a.now(), core.GitIdentityNotSaved{WorktreeID: ev.WorktreeID, Why: gitRowFailed("Could not save git's name and email", err).Error()})
				return
			case who == "":
				a.apply(a.now(), core.GitIdentityNotSaved{WorktreeID: ev.WorktreeID, Why: "They are saved, but this repository's own git settings leave the name or the email empty."})
			default:
				a.apply(a.now(), core.SetCommitIdentity{WorktreeID: ev.WorktreeID, Identity: who})
			}
			a.readIdentities()
		})
	})
}

func (a *App) readIdentities() {
	for _, card := range a.State.Approvals {
		if !card.Open() || !card.LacksIdentity() {
			continue
		}
		_, wt, ok := a.worktreeOf(card.ShipFor())
		if !ok {
			continue
		}
		dir := expandHome(a.Files, wt.Path)
		g := a.gitAt(dir)
		a.background(func() {
			who, err := a.commitsAs(context.Background(), g, dir)
			if err != nil || who == "" {
				return
			}
			a.post(func() { a.apply(a.now(), core.SetCommitIdentity{WorktreeID: wt.ID, Identity: who}) })
		})
	}
}
