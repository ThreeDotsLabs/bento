package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

type mergeWatch struct {
	checking   map[core.ID]bool
	leaving    map[core.ID]core.ID
	closedTold map[core.ID]int
}

func (a *App) mergedRemoval(now time.Time, id core.ID, f core.Freshness) {
	_, wt, ok := a.worktreeOf(id)
	if !ok || wt.RemoveOnMerge == nil || wt.Removing || f.PR == nil || a.merges.checking[id] {
		return
	}
	w := *wt.RemoveOnMerge
	if !w.WaitsFor(*f.PR) {
		return
	}
	name := wt.DisplayName()
	words := a.Host(id).Words
	if !f.PR.HeadMatches {
		a.mergeStays(now, wt, name+" stays: committed after "+words.Ref(f.PR.Number)+" merged",
			"Its branch has commits its "+words.PR+" did not merge. Nothing was removed.",
			removeAnyway(id, nil, "", w.DeleteBranch))
		return
	}
	if a.State.ActiveWorktreeID == id {
		if a.merges.leaving == nil {
			a.merges.leaving = map[core.ID]core.ID{}
		}
		if _, told := a.merges.leaving[id]; !told {
			a.apply(now, core.AddNotice{Notice: core.Notice{Info: true, WorktreeID: id,
				Title:   words.Ref(f.PR.Number) + " merged: " + name + " goes when you leave it",
				Body:    "Removed as " + byWords(w.By) + " asked, with Undo, once you are in another worktree.",
				Actions: []core.NoticeAction{{Label: "Keep It", Cmd: core.KeepWorktree{ID: id, User: true}}}}})
			a.merges.leaving[id] = a.State.Notices[len(a.State.Notices)-1].ID
		}
		return
	}
	if a.merges.checking == nil {
		a.merges.checking = map[core.ID]bool{}
	}
	a.merges.checking[id] = true
	path, pr, mergedAt := expandHome(a.Files, wt.Path), f.PR.Number, f.PR.MergedAt
	a.background(func() {
		a.editor.writes.Wait()
		dirty, err := worktree.Dirty(a.gitAt(path))
		a.post(func() {
			now := a.now()
			delete(a.merges.checking, id)
			_, wt, ok := a.worktreeOf(id)
			if !ok || wt.RemoveOnMerge == nil || wt.Removing {
				return
			}
			if err == nil {
				dirty = a.withUnsaved(id, dirty)
			}
			files := statusPaths(dirty)
			switch {
			case err != nil:
				a.mergeStays(now, wt, name+" stays: bento could not read it",
					"git: "+lastGitLine(err.Error())+". Nothing was removed.",
					removeAnyway(id, nil, lastGitLine(err.Error()), w.DeleteBranch))
			case len(files) > 0:
				a.mergeStays(now, wt, name+" stays: "+filesWords(files),
					words.Ref(pr)+" merged, but these are in no commit. Nothing was removed.",
					removeAnyway(id, dirty, "", w.DeleteBranch))
			case a.State.ActiveWorktreeID == id:
				a.mergedRemoval(now, id, core.Freshness{PR: &core.MergedPR{Number: pr, MergedAt: mergedAt, HeadMatches: true}})
			default:
				a.dropLeaving(id)
				_ = a.Dispatch(now, core.RemoveWorktree{ID: id, DeleteBranch: w.DeleteBranch, KeepDefaults: true, Undoable: true, Merged: true, By: "with " + words.Ref(pr)})
			}
		})
	})
}

func removeAnyway(id core.ID, dirty []string, unread string, deleteBranch bool) core.NoticeAction {
	return core.NoticeAction{Label: "Remove Anyway…", Cmd: core.AskRemove{Ask: core.RemoveAsk{WorktreeID: id, Files: dirty, Unread: unread,
		DeleteBranch: deleteBranch, BranchSet: true}}}
}

func (a *App) mergeStays(now time.Time, wt core.Worktree, title, body string, anyway core.NoticeAction) {
	a.dropLeaving(wt.ID)
	_ = a.Dispatch(now, core.KeepWorktree{ID: wt.ID})
	a.apply(now, core.AddNotice{Notice: core.Notice{Title: title, Body: body, WorktreeID: wt.ID,
		Actions: []core.NoticeAction{{Label: "Show Changes", Cmd: core.ShowChanges{WorktreeID: wt.ID}, Plain: true}, anyway}}})
}

func (a *App) dropLeaving(id core.ID) {
	n, ok := a.merges.leaving[id]
	if !ok {
		return
	}
	delete(a.merges.leaving, id)
	if _, there := a.notice(n); there {
		_ = a.Dispatch(a.now(), core.DismissNotice{ID: n})
	}
}

func (a *App) tickMergeRemovals(now time.Time) {
	for id := range a.merges.leaving {
		_, wt, ok := a.worktreeOf(id)
		if !ok || wt.RemoveOnMerge == nil || wt.Removing {
			a.dropLeaving(id)
			continue
		}
		if a.State.ActiveWorktreeID == id {
			continue
		}
		a.dropLeaving(id)
		a.readFreshness(id)
	}
}

func (a *App) watchMergedPRs(spaceID core.ID, open map[string]int) {
	sp, ok := a.State.Space(spaceID)
	if !ok || len(sp.Worktrees) == 0 {
		return
	}
	for _, wt := range sp.Worktrees {
		w := wt.RemoveOnMerge
		if w == nil || wt.Removing {
			continue
		}
		n, isOpen := open[wt.Branch]
		switch {
		case w.PR == 0 && isOpen:
			_ = a.Dispatch(a.now(), core.RemoveWhenMerged{ID: wt.ID, By: w.By, Caller: w.Caller, PR: n, DeleteBranch: w.DeleteBranch, At: w.At, PRWords: coreWords(a.spaceWords(spaceID))})
		case w.PR != 0 && !isOpen && a.merges.closedTold[wt.ID] != w.PR:
			a.closedPRCheck(sp, wt.ID, w.PR)
		}
	}
}

func (a *App) closedPRCheck(sp core.Space, id core.ID, n int) {
	if a.conc.prLoads == nil {
		a.conc.prLoads = map[string][]func(error){}
	}
	key := fmt.Sprintf("%s#%d", sp.ID, n)
	a.conc.prLoads[key] = append(a.conc.prLoads[key], func(err error) {
		d, ok := a.PRDetail(sp.Worktrees[0].ID, n)
		_, wt, there := a.worktreeOf(id)
		if err != nil || !ok || d.PR.State != "CLOSED" || !there || wt.RemoveOnMerge == nil || wt.RemoveOnMerge.PR != n {
			return
		}
		if a.merges.closedTold == nil {
			a.merges.closedTold = map[core.ID]int{}
		}
		a.merges.closedTold[id] = n
		words := a.spaceWords(sp.ID)
		a.apply(a.now(), core.AddNotice{Notice: core.Notice{WorktreeID: id,
			Title: words.Ref(n) + " was closed without merging: " + wt.DisplayName() + " stays",
			Body:  byWords(wt.RemoveOnMerge.By) + " asked to remove it once " + words.Ref(n) + " merged. Keep it, or remove it now (with Undo).",
			Actions: []core.NoticeAction{{Label: "Keep It", Cmd: core.KeepWorktree{ID: id, User: true}, Plain: true},
				{Label: "Remove…", Cmd: core.AskRemove{Ask: core.RemoveAsk{WorktreeID: id, DeleteBranch: wt.RemoveOnMerge.DeleteBranch, BranchSet: true}}}}}})
	})
	a.refreshPRDetail(sp.Worktrees[0].ID, n)
}

func byWords(by string) string {
	if strings.TrimSpace(by) == "" {
		return "an agent"
	}
	return by
}

func filesWords(files []string) string {
	if len(files) == 1 {
		return "1 uncommitted file, " + files[0]
	}
	shown := files
	if len(shown) > 3 {
		shown = shown[:3]
	}
	words := fmt.Sprintf("%d uncommitted files: %s", len(files), strings.Join(shown, ", "))
	if len(files) > 3 {
		words += "…"
	}
	return words
}

func (a *App) tellKept(now time.Time, ev core.MergeRemovalKept) {
	ag, ok := a.State.AgentForPane(ev.Caller)
	if !ok {
		return
	}
	text := fmt.Sprintf("bento: the user kept %s: it is no longer removed when %s.", ev.Name, core.MergeRemoval{PR: ev.PR, PRWords: coreWords(a.Host(ev.ID).Words)}.WaitWords())
	_ = a.Dispatch(now, core.QueuePrompt{AgentID: ag.ID, Text: text, At: now})
}
