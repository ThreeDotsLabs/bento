package app

import (
	"context"
	"errors"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

func errMainCutWaits(branch, place string) error {
	return errors.New("bento quit while it updated " + possessive(branch) + " folder on " + place + " and is reading what state the folder is in: try again once its balloon says it")
}

func (a *App) offerMainCut(ctx context.Context, wt core.Worktree, dir string) {
	r := a.realAt(dir)
	cut, ok, err := gitdiff.ReadMainCut(a.Files, ctx, r)
	if err != nil || !ok {
		return
	}
	a.post(func() {
		_, cur, still := a.worktreeOf(wt.ID)
		if a.mainCutSaid[wt.ID] {
			return
		}
		if !still {
			a.background(func() { _ = gitdiff.ForgetMainCut(a.Files, context.Background(), r, cut) })
			return
		}
		if a.mainCutSaid == nil {
			a.mainCutSaid = map[core.ID]bool{}
		}
		a.mainCutSaid[wt.ID] = true
		a.apply(a.now(), core.AddNotice{Notice: a.mainCutNotice(cur, cut)})
		a.background(func() { _ = gitdiff.ForgetMainCut(a.Files, context.Background(), r, cut) })
	})
}

func (a *App) mainCutNotice(wt core.Worktree, cut gitdiff.MainCut) core.Notice {
	main := cut.Main
	_, forKnown := a.State.RemEnv(core.ID(main.RemEnv))
	branch := cmpBranch(main.Branch)
	said := "bento quit while it updated " + possessive(branch) + " folder on " + a.State.PlaceName(wt.RemEnv)
	n := core.Notice{Kind: core.UpdateKind, WorktreeID: wt.ID}
	switch {
	case cut.Done():
		n.Title, n.Info = said+": git finished, "+branch+" is at "+short(cut.Head), true
	case cut.Untouched():
		n.Title = said + ": nothing changed, " + branch + " is where it was"
		if act, ok := a.mainCutAgain(wt, cut); ok && forKnown {
			n.Body = act.Label + " does it again."
			n.Actions = []core.NoticeAction{act}
		}
	default:
		n.Title = said + ": git stopped part way"
		n.Body, n.Actions = mainCutLeft(wt, cut, branch)
	}
	return n
}

func mainCutLeft(wt core.Worktree, cut gitdiff.MainCut, branch string) (string, []core.NoticeAction) {
	var says []string
	switch cut.Head {
	case cut.From:
		says = append(says, branch+" is still where it was")
	case cut.Onto:
		says = append(says, branch+" is at the commit it was going to")
	default:
		says = append(says, branch+" is at another commit ("+short(cut.Head)+")")
	}
	if cut.Lock != "" {
		says = append(says, "git's lock file is left in it ("+core.PlacePath(cut.Lock)+"): delete that file once no git runs there, then git works in the folder again")
	}
	if cut.Open != "" {
		says = append(says, "a "+cut.Open+" is open in it")
	}
	switch {
	case cut.NewUnknown:
		says = append(says, "files changed that weren't before it ran")
	case cut.New == 1:
		says = append(says, "1 file changed that wasn't before it ran")
	case cut.New > 1:
		says = append(says, plural(cut.New, "file", "files")+" changed that weren't before it ran")
	}
	body := strings.Join(says, "; ") + "."
	switch {
	case cut.Open == "merge" || cut.Open == "rebase":
		return body, []core.NoticeAction{{Label: "Abort " + strings.ToUpper(cut.Open[:1]) + cut.Open[1:], Cmd: core.AbortUpdate{WorktreeID: wt.ID}}}
	case cut.New > 0 || cut.NewUnknown:
		return body, []core.NoticeAction{{Label: "Show Changes", Cmd: core.ShowChanges{WorktreeID: wt.ID}}}
	}
	return body, nil
}

func (a *App) mainCutAgain(wt core.Worktree, cut gitdiff.MainCut) (core.NoticeAction, bool) {
	remEnv := core.ID(cut.Main.RemEnv)
	on := core.ID("")
	if _, w, ok := a.worktreeOf(core.ID(cut.Main.Worktree)); ok && w.RemEnv == remEnv {
		on = w.ID
	} else if sp, _, ok := a.worktreeOf(wt.ID); ok {
		for _, w := range sp.Worktrees {
			if w.RemEnv == remEnv {
				on = w.ID
				break
			}
		}
	}
	if on == "" {
		return core.NoticeAction{}, false
	}
	if cut.Main.Act == gitdiff.MainBring {
		return core.NoticeAction{Label: core.BringMainLabel, Cmd: core.BringRemEnvMain{WorktreeID: on}}, true
	}
	return core.NoticeAction{Label: core.UseMacMainLabel(cmpBranch(cut.Main.Branch)), Cmd: core.UseMacMainThere{WorktreeID: on}}, true
}
