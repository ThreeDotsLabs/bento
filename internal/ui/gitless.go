package ui

import (
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const noGitBranch = "no git"

func needsGit(sp core.Space, it menuItem) menuItem {
	if !sp.NoGit {
		return it
	}
	it.disabled, it.hint, it.action, it.sub, it.danger = true, core.NeedsGit, nil, nil, false
	return it
}

func (u *UI) needsGitAt(wt core.ID, it menuItem) menuItem {
	if u.state.GitOf(wt) {
		return it
	}
	return needsGit(core.Space{NoGit: true}, it)
}

func needsGitAll(sp core.Space, items []menuItem) []menuItem {
	if !sp.NoGit {
		return items
	}
	for i := range items {
		if items[i].id != "" {
			items[i] = needsGit(sp, items[i])
		}
	}
	return items
}

var gitChords = map[keymap.Action]bool{
	keymap.NewWorktree: true, keymap.MoveChanges: true, keymap.RemoveWorktree: true,
	keymap.CreatePullRequest: true, keymap.RefreshPulls: true, keymap.OpenOnGitHub: true,
	keymap.CommitAndPush: true, keymap.ShipStart: true,
	keymap.ShipAsk: true, keymap.Push: true, keymap.RollbackSelected: true,
	keymap.RefreshChanges: true, keymap.EditorAnnotate: true,
	keymap.Commit: true, keymap.ToggleCommit: true, keymap.TogglePullRequests: true,
}

func gitWindow(id toolWindowID) bool { return id == twCommit || id == twPulls }

func (u *UI) activeNoGit() (core.Space, bool) {
	sp, ok := u.dockSpace()
	return sp, ok && sp.NoGit
}

func (u *UI) sayNoGit(sp core.Space) {
	u.sink.Push(core.AddNotice{Notice: core.Notice{Title: core.NoGitWhy(sp.Name)}})
}

func (u *UI) noGitWindow(gtx layout.Context, id string, sp core.Space) layout.Dimensions {
	return layout.Center.Layout(gtx, labelledBox(id, u.label(theme.FontUI, theme.TextSize, theme.TextDim, core.NoGitWhy(sp.Name)).Layout))
}
