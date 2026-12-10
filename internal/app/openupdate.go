package app

import (
	"context"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

func (a *App) offerOwnOpen(ctx context.Context, wt core.Worktree, dir string) {
	own, ok, err := gitdiff.ReadOwnOpen(a.Files, ctx, a.realAt(dir))
	if err != nil || !ok {
		return
	}
	a.post(func() {
		_, cur, still := a.worktreeOf(wt.ID)
		if !still || a.ownOpenUpdate(wt.ID) || a.ownOpenSaid[wt.ID] {
			return
		}
		if a.ownOpenSaid == nil {
			a.ownOpenSaid = map[core.ID]bool{}
		}
		a.ownOpenSaid[wt.ID] = true
		a.apply(a.now(), core.AddNotice{Notice: ownOpenNotice(cur, own)})
	})
}

func ownOpenNotice(wt core.Worktree, own gitdiff.OwnUpdate) core.Notice {
	verb := strings.ToUpper(own.Op[:1]) + own.Op[1:]
	return core.Notice{
		Kind: core.UpdateKind, WorktreeID: wt.ID,
		Title: "bento's " + own.Op + " is still open in " + wt.Branch,
		Body:  "bento quit before it was finished or aborted. Abort " + verb + " takes " + wt.Branch + " back to where it was; or finish it (git " + own.Op + " --continue).",
		Actions: []core.NoticeAction{{
			Label: "Abort " + verb, Cmd: core.AbortUpdate{WorktreeID: wt.ID, Op: own.Op, From: own.From, Onto: own.Onto},
		}},
	}
}
