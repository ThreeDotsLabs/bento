package ui

import (
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) SetLogSource(s uiview.LogSource) { u.logs = s }

func (u *UI) Logs() uiview.LogSource { return u.logs }

func (u *UI) backInBranchWindow() bool {
	wt, ok := u.DockWorktree()
	if !ok {
		return false
	}
	if u.focusArea == uiview.AreaPulls && wt.PR.Commit != "" && wt.PR.Shows() == core.TabPR {
		u.sink.Push(core.CloseWindowCommit{WorktreeID: wt.ID, From: core.SidePR})
		return true
	}
	if u.focusArea != uiview.AreaBranch {
		return false
	}
	side := u.BranchSide(wt)
	if wt.PR.Branch.History.OpenFrom(side) == "" {
		return false
	}
	u.sink.Push(core.CloseWindowCommit{WorktreeID: wt.ID, From: side})
	return true
}

func (u *UI) showBranchSide(gtx layout.Context, history bool) {
	wt, ok := u.DockWorktree()
	if !ok {
		return
	}
	side := core.SideChanges
	if history {
		side = core.SideHistory
	}
	if u.BranchSide(wt) != side {
		u.sink.Push(core.SetBranchSide{WorktreeID: wt.ID, Side: side})
	}
	u.ShowToolWindow(uiview.TwBranch)
	u.FocusToolWindow(gtx, uiview.TwBranch)
}

func (u *UI) prCommitOf(wt core.ID) string {
	w, ok := u.state.Worktree(wt)
	if !ok {
		return ""
	}
	return w.PR.Commit
}
