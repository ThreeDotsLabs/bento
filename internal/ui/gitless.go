package ui

import (
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) NeedsGitAt(wt core.ID, it menus.MenuItem) menus.MenuItem {
	if u.state.GitOf(wt) {
		return it
	}
	return shipview.NeedsGit(core.Space{NoGit: true}, it)
}

var gitChords = map[keymap.Action]bool{
	keymap.NewWorktree: true, keymap.MoveChanges: true, keymap.RemoveWorktree: true,
	keymap.CreatePullRequest: true, keymap.RefreshPulls: true, keymap.OpenOnGitHub: true,
	keymap.CommitNow: true, keymap.CommitAndPush: true, keymap.ShipStart: true,
	keymap.ShipAsk: true, keymap.Push: true, keymap.RollbackSelected: true,
	keymap.RefreshChanges: true, keymap.EditorAnnotate: true,
	keymap.Commit: true, keymap.ToggleCommit: true, keymap.ToggleBranch: true, keymap.BranchChanges: true, keymap.BranchHistory: true, keymap.TogglePullRequests: true,
	keymap.PRToDraft: true, keymap.PRReady: true, keymap.PRRerequestReview: true,
	keymap.PRClose: true, keymap.PRReopen: true, keymap.PREdit: true,
	keymap.PRRerunFailed: true, keymap.RunWorkflow: true,
	keymap.NewIssue: true, keymap.IssueClose: true, keymap.IssueReopen: true, keymap.IssueEdit: true,
	keymap.AddToGit: true, keymap.KeepOnDisk: true, keymap.AddToGitignore: true, keymap.IgnoreForMe: true,
	keymap.Update: true, keymap.PullBranch: true, keymap.MergeIntoBase: true, keymap.FetchMain: true, keymap.BringMainHere: true, keymap.UseMacMainThere: true,
	keymap.ShipReword: true, keymap.ShipUndoCommit: true, keymap.RemoveWhenMerged: true, keymap.AddRemote: true,
}

func (u *UI) ActiveNoGit() (core.Space, bool) {
	sp, ok := u.DockSpace()
	return sp, ok && sp.NoGit
}

func (u *UI) sayNoGit(sp core.Space) {
	u.sink.Push(core.AddNotice{Notice: core.Notice{Title: core.NoGitWhy(sp.Name)}})
}

func (u *UI) NoGitWindow(gtx layout.Context, id string, sp core.Space) layout.Dimensions {
	return layout.Center.Layout(gtx, kit.LabelledBox(id, u.Label(theme.FontUI, theme.TextSize, theme.TextDim, core.NoGitWhy(sp.Name)).Layout))
}
