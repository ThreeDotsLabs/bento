package core

import "slices"

func (a *applier) bentoOwns(spaceID ID, f WorktreeInfo) bool {
	if _, making := a.s.FirstTabs[firstTabKey(spaceID, f.Branch)]; making {
		return true
	}
	return slices.ContainsFunc(a.s.Removed, func(r RemovedWorktree) bool {
		return r.SpaceID == spaceID && r.Worktree.Path == f.Path
	})
}

func (a *applier) settleGone() {
	for si := range a.s.Spaces {
		sp := &a.s.Spaces[si]
		for i := len(sp.Worktrees) - 1; i > 0; i-- {
			wt := sp.Worktrees[i]
			if !wt.Gone || wt.Removing || len(wt.Tabs) > 0 {
				continue
			}
			next := neighbour(sp, wt.ID)
			nextID, nextTab := next.ID, next.ActiveTabID
			agents := a.forgetWorktree(wt.ID)
			sp.Worktrees = slices.Delete(sp.Worktrees, i, i+1)
			a.emit(WorktreeRemoved{ID: wt.ID, SpaceID: sp.ID, Branch: wt.Branch, Path: wt.Path, AgentIDs: agents})
			if a.s.ActiveWorktreeID == wt.ID {
				a.landSelection(sp.ID, nextID, nextTab)
			}
		}
	}
}

const goneWhy = "the worktree was removed outside bento"
