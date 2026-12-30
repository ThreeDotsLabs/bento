package core

import (
	"slices"
	"time"
)

func (s *State) RemEnvLeftName(wt Worktree) string {
	if h, ok := s.RemEnv(wt.RemEnv); ok {
		return h.Name
	}
	if wt.LeftRemEnv != "" {
		return wt.LeftRemEnv
	}
	return "its remote environment"
}

func (s *State) FromBentoRefused(wt Worktree) string {
	if !s.WorktreePlace(wt).remote() {
		return "it is on this Mac: Remove Worktree removes it"
	}
	if !s.RemEnvGone(wt) {
		name := s.RemEnvLeftName(wt)
		return name + " is in Bento: Remove Worktree removes it there; to take it out of Bento alone, remove " + name + " from Bento first"
	}
	return ""
}

func (a *applier) removeFromBento(sp *Space, wt *Worktree, by string) error {
	return a.dropFromBento(sp, wt, by, true)
}

func (a *applier) dropFromBento(sp *Space, wt *Worktree, by string, tell bool) error {
	if why := a.s.FromBentoRefused(*wt); why != "" {
		return ValidationError{why}
	}
	if err := a.s.moveHoldsRefused(wt.ID); err != nil {
		return err
	}
	id := wt.ID
	a.keepRemoved(sp, wt, by)
	var panes []ID
	for i := range wt.Tabs {
		for j := range wt.Tabs[i].Panes {
			panes = append(panes, wt.Tabs[i].Panes[j].ID)
		}
	}
	for _, id := range panes {
		a.withdraw(id, "its worktree was removed from bento", a.now, false)
	}
	went := WaitingWentSays(a.s.WaitingIn(*wt))
	agents := a.forgetWorktree(id)
	a.emit(WorktreeTabsClosed{ID: id, AgentIDs: agents})
	if i := slices.IndexFunc(a.s.Removed, func(r RemovedWorktree) bool { return r.Worktree.ID == id }); i >= 0 {
		r := &a.s.Removed[i]
		r.Index = slices.IndexFunc(sp.Worktrees, func(w Worktree) bool { return w.ID == id })
		r.Gone, r.At, r.FromBento = true, a.now, true
		r.Worktree.RemoveOnMerge = nil
	}
	removed := *wt
	body := FromBentoStays(removed.Branch, a.s.RemEnvLeftName(removed))
	if went != "" {
		body += " " + upperFirst(went) + "."
	}
	next := neighbour(sp, id).ID
	childrenTakeItsPlace(sp, id)
	sp.Worktrees = slices.DeleteFunc(sp.Worktrees, func(w Worktree) bool { return w.ID == id })
	a.emit(WorktreeRemoved{ID: id, SpaceID: sp.ID, Branch: removed.Branch, Path: removed.Path, AgentIDs: agents})
	if a.s.ActiveWorktreeID == id {
		_, n := a.s.worktree(next)
		a.landSelection(sp.ID, n.ID, n.ActiveTabID)
	}
	if !tell {
		return nil
	}
	return a.apply(AddNotice{Notice: Notice{
		Title: removed.DisplayName() + " removed from Bento", Body: body,
		Info: true, Until: a.now.Add(FromBentoUndoFor),
		Actions: []NoticeAction{{Label: "Undo", Cmd: UndoRemove{ID: id}}},
	}})
}

const FromBentoUndoFor = 10 * time.Second

func FromBentoStays(branch, place string) string {
	if branch == "" || branch == "HEAD" {
		return "Its folder stays on " + place + "."
	}
	return "Its folder and its branch " + branch + " stay on " + place + "."
}

func (a *applier) restoreFromBento(r RemovedWorktree) error {
	if i := slices.IndexFunc(a.s.Removed, func(x RemovedWorktree) bool { return x.Worktree.ID == r.Worktree.ID }); i >= 0 {
		a.s.Removed[i].Worktree.Tabs, a.s.Removed[i].Worktree.ActiveTabID, a.s.Removed[i].Agents = nil, "", nil
	}
	return a.restoreWorktree(RestoreWorktree{ID: r.Worktree.ID})
}
