package app

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (a *App) ownRemovalsOnly(caller concierge.Caller, raw []byte) error {
	if !caller.Agent() || caller.Access == core.AgentsReadAsk {
		return nil
	}
	items, err := writeItems(raw)
	if err != nil {
		return err
	}
	_, own, _, ok := a.State.Pane(caller.ID)
	if !ok {
		return errors.New("this session is not an agent tab of the app")
	}
	sc := a.scopeOf(caller.ID)
	for i, m := range items {
		_, wt, err := a.findWorktree(sc, arg(m, "worktree"))
		if err != nil {
			return fmt.Errorf("item %d: %w", i+1, err)
		}
		if wt.ID != own.ID && wt.Parent != own.ID {
			return fmt.Errorf("item %d: %s is not your worktree (%s) or one made from it: your access removes only those. Ask the user to remove it, or to choose Read and ask in %s", i+1, wt.DisplayName(), own.DisplayName(), core.AgentTabsCanPlace)
		}
	}
	return nil
}

func (a *App) removeRow(sc toolScope, row core.ApprovalItem, sp core.Space, wt core.Worktree, p map[string]string) (core.ApprovalItem, error) {
	switch p["when"] {
	case "", "now":
		p["when"] = ""
	case "merged":
	default:
		return row, fmt.Errorf(`when is "merged", or left out to remove it now, not %q`, p["when"])
	}
	if why := cmp.Or(a.State.MoveHolds(wt.ID), a.State.PlaceSilentWhy(wt.ID)); why != "" {
		return row, fmt.Errorf("%s can't be removed: %s", a.State.OnPlace(wt), why)
	}
	if p["from_bento_only"] == "true" {
		if why := a.State.FromBentoRefused(wt); why != "" {
			return row, fmt.Errorf("%s can't be removed from Bento alone: %s", wt.DisplayName(), why)
		}
		if p["when"] != "" {
			return row, errors.New("from_bento_only takes no when: nothing there could be checked again")
		}
		row.Title = "Remove worktree " + sp.Name + " / " + wt.DisplayName() + " from Bento"
		row.Detail = core.FromBentoStays(wt.Branch, a.State.RemEnvLeftName(wt)) + " · " + a.closesWords(sc, wt) + " · Undo after"
		return row, nil
	}
	if a.State.RemEnvGone(wt) {
		return row, fmt.Errorf("%s can't be removed: %s is no longer in Bento, so nothing can reach it; from_bento_only: true takes it out of Bento and leaves its folder there", wt.DisplayName(), a.State.RemEnvLeftName(wt))
	}
	delete(p, "pr")
	w := a.spaceWords(sp.ID)
	putWords(p, w)
	var parts []string
	pr, hasPR := a.PRForBranch(wt.ID)
	if hasPR {
		parts = append(parts, w.Short+" "+w.Ref(pr.Number)+" "+strings.ToLower(pr.State))
	}
	where := sp.Name + " / " + a.State.OnPlace(wt)
	row.Title = "Remove worktree " + where
	if p["when"] == "merged" {
		switch {
		case hasPR && pr.Open():
			p["pr"] = strconv.Itoa(pr.Number)
			row.Title = "Remove " + where + " once " + w.Ref(pr.Number) + " merges"
		case a.opensPR(sc, wt.ID):
			row.Title = "Remove " + where + " once its " + w.PR + " merges"
		default:
			return row, fmt.Errorf("no %s is open for %s: stage open_pr above this step, or remove it without when", w.PR, wt.DisplayName())
		}
		row.Verb = "Remove Once Merged"
		parts = append(parts, "then bento checks it again: kept if anything is uncommitted or committed after the merge, or while you are in it")
	}
	if p["delete_branch"] == "true" {
		parts = append(parts, "deletes the branch")
	} else {
		parts = append(parts, "keeps the branch")
	}
	parts = append(parts, a.closesWords(sc, wt), "Undo after")
	row.Detail = strings.Join(parts, " · ")
	return row, nil
}

func (a *App) opensPR(sc toolScope, wt core.ID) bool {
	card, ok := a.State.ProposalOf(sc.pane)
	if !ok {
		return false
	}
	return slices.ContainsFunc(slices.Concat(card.Items, card.Next), func(it core.ApprovalItem) bool {
		return it.Kind == core.KindOpenPR && !it.Off && it.Step != nil && it.Step.Worktree == wt
	})
}

func (a *App) closesWords(sc toolScope, wt core.Worktree) string {
	var names []string
	for _, ag := range a.State.Agents {
		if ag.WorktreeID != wt.ID {
			continue
		}
		name := cmp.Or(ag.Name, a.tabTitle(ag.TabID), string(core.AgentClaude))
		switch {
		case ag.PaneID == sc.pane:
			name += " (you)"
		case ag.Status == core.Working:
			name += " (working)"
		}
		names = append(names, name)
	}
	if len(names) == 0 {
		return "no agent runs there"
	}
	return "closes " + strings.Join(names, ", ")
}

func (a *App) executeRemove(now time.Time, it core.ApprovalItem, in map[string]string, done rowDone) {
	p := it.Params
	id := core.ID(p["worktree"])
	if p["when"] == "merged" {
		n, _ := strconv.Atoi(cmp.Or(p["pr"], in["pr"]))
		by, caller := "", core.ID("")
		if card, ok := a.cardOfItem(it.ID); ok {
			by, caller = card.CallerName, card.Caller
		}
		w := core.PRWordsIn(p)
		if err := a.Dispatch(now, core.RemoveWhenMerged{ID: id, By: by, Caller: caller, PR: n, DeleteBranch: p["delete_branch"] == "true", At: now, PRWords: w}); err != nil {
			done.onErr(err)
			return
		}
		what := "its " + w.PR()
		if n > 0 {
			what = w.Ref(n)
		}
		done(rowResult{Note: "waits for " + what + " to merge; bento then checks it again and removes it, with Undo"})
		a.readFreshness(id)
		return
	}
	by := "by an agent"
	if card, ok := a.cardOfItem(it.ID); ok {
		if ag, ok := a.State.AgentForPane(card.Caller); ok && ag.Name != "" {
			by = "by " + ag.Name
		} else if card.Caller == core.CallerConcierge {
			by = "by the Concierge"
		}
	}
	if p["from_bento_only"] == "true" {
		if err := a.Dispatch(now, core.RemoveWorktree{ID: id, FromBentoOnly: true, KeepDefaults: true, By: by}); err != nil {
			done.onErr(err)
			return
		}
		done(rowResult{Note: "removed from Bento; its folder stays where it was, with Undo"})
		return
	}
	if err := a.Dispatch(now, core.RemoveWorktree{ID: id, DeleteBranch: p["delete_branch"] == "true", KeepDefaults: true, Undoable: true, By: by}); err != nil {
		done.onErr(err)
		return
	}
	card, _ := a.cardOfItem(it.ID)
	a.waitForRemoval(id, &removalWait{
		done: func(err error) {
			if errors.Is(err, errRemovalKept) {
				done(rowResult{Err: err, Skipped: true})
				return
			}
			done.onErr(err)
		},
		asks: func(about string) {
			a.rowWait(card.ID, it.ID, core.StepWait{What: "bento asks before it removes " + about, Who: "the user", Since: a.now()}, false)
		},
	})
}
