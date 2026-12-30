package ui

import (
	"path"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/search"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) TypedCommit(wt core.Worktree, message string) search.CommitReady {
	if sp, ok := u.state.SpaceOfWorktree(wt.ID); ok && sp.NoGit {
		return search.CommitReady{Why: core.NoGitWhy(sp.Name)}
	}
	if wt.Changes.Committing() {
		return search.CommitReady{Why: shipview.CommitRunning}
	}
	unsaved, kept := u.UnsavedFile(wt.ID)
	if kept {
		return search.CommitReady{Why: path.Base(unsaved) + " has unsaved changes in an editor tab"}
	}
	if u.changes == nil {
		return search.CommitReady{}
	}
	if !u.popup.typedChanges[wt.ID] {
		if u.popup.typedChanges == nil {
			u.popup.typedChanges = map[core.ID]bool{}
		}
		u.popup.typedChanges[wt.ID] = true
		u.sink.Push(core.RefreshChanges{WorktreeID: wt.ID})
	}
	ch, read := u.changes.Changes(wt.ID)
	if !read {
		return search.CommitReady{}
	}
	files, why := u.CommitTakes(wt, ch, message)
	if nothing := why == shipview.NothingToCommit; nothing && unsaved != "" {
		return search.CommitReady{}
	} else if why != "" {
		return search.CommitReady{Why: why, Nothing: nothing}
	}
	return search.CommitReady{Files: files, Read: true}
}

func (u *UI) pollCommitRefused() {
	id := u.state.CommitRefused
	if id == "" || id == u.commitRefusedShown {
		if id == "" {
			u.commitRefusedShown = ""
		}
		return
	}
	u.commitRefusedShown = id
	u.sink.Push(core.CommitRefusalShown{})
	if wt, ok := u.DockWorktree(); ok && wt.ID == id {
		u.ShowToolWindow(uiview.TwCommit)
		return
	}
	if wt, ok := u.WorktreeByID(id); ok {
		u.OpenCommitWindow(wt)
		u.Commit.FocusMessage = true
	}
}
