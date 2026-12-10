package app

import (
	"context"
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

func (a *App) finishStacks(ctx context.Context, spID core.ID, wt core.Worktree, dir string) {
	ends, _, err := gitdiff.FinishStackRecords(ctx, a.Files, a.realAt(dir), a.realAt, stackLockAlive(a.State.WorktreePlace(wt)))
	if err != nil || len(ends) == 0 {
		return
	}
	a.post(func() {
		now := a.now()
		sp, ok := a.State.Space(spID)
		if !ok {
			return
		}
		for _, end := range ends {
			n := core.Notice{Kind: core.UpdateKind, WorktreeID: wt.ID, Title: end.Title(), Body: end.Words()}
			for _, w := range sp.Worktrees {
				if w.PR.Number > 0 && (slices.Contains(end.Finished, w.Branch) || slices.Contains(end.NotReached, w.Branch) || slices.Contains(end.Changed, w.Branch)) {
					n.WorktreeID = w.ID
					n.Actions = []core.NoticeAction{{Label: "Rebase Stack", Cmd: core.PRAction{WorktreeID: w.ID, Number: w.PR.Number, Kind: core.PRRebaseStack}}}
					break
				}
			}
			a.apply(now, core.AddNotice{Notice: n})
		}
		for _, w := range sp.Worktrees {
			a.refreshIfLoaded(w.ID)
		}
	})
}

func stackLockAlive(at core.Place) gitdiff.StackLockAlive {
	if !at.FoldersOnThisMac() {
		return nil
	}
	return func(pid int) (bool, bool) { return processRuns(pid), true }
}
