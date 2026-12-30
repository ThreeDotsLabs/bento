package ui

import (
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/ui/codeview"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) LayoutAgentTerminal(gtx layout.Context, pane core.Pane) layout.Dimensions {
	return u.Term.Layout(&u.WindowView, gtx, pane, u.shells(pane.ID))
}

func (u *UI) BranchFilesDeletable() bool {
	wt, ok := u.DockWorktree()
	return ok && (wt.PR.Branch.InDiff && u.Br.BranchFilesDeletable() || wt.PR.InDiff && u.Prs.BranchFilesDeletable())
}

func (u *UI) OpenNavPopup(n codeview.NavPopup, l uiview.PopupList) {
	u.popup = popupState{NavPopup: n, PopupList: l}
}

func (u *UI) NavPopupRef() codeview.NavPopupRef {
	return codeview.NavPopupRef{NavPopup: &u.popup.NavPopup, PopupList: &u.popup.PopupList}
}

func (u *UI) PopupDigitRow(n int) int { return u.popup.digitRow(n) }

func (u *UI) PopupRowKey(i int) string { return u.popup.rowKey(i) }

func (u *UI) RowWidgets(id core.ID) (*widget.Clickable, *menus.Menu) {
	st := u.Row(id)
	return &st.Click, &st.Menu
}

func (u *UI) FocusToolWindowOf(gtx layout.Context, a uiview.FocusArea) {
	u.FocusToolWindow(gtx, windowOfArea(a))
}

func (u *UI) RenamingFile(key string, id core.ID) bool {
	return u.rename.active(uiview.RenameFile, id) && u.rename.host == key
}

func (u *UI) LayoutRenameEditor(gtx layout.Context, id string) layout.Dimensions {
	return u.rename.editor(u, gtx, id)
}

func (u *UI) MdReading() core.EditorSettings {
	e := u.state.Settings.Editor
	if u.dialog.kind == uiview.DialogSettings && u.Settings.Editor.MdLoaded {
		u.Settings.Editor.StageReading(&e)
	}
	return e
}

func (u *UI) CommitHash(path string) string { return u.Commit.Insights.Hashes[path] }

func (u *UI) DiffRef() *codeview.DiffPane { return &u.diff }

func (u *UI) ReviewRef() *codeview.ReviewState { return &u.review }

func (u *UI) SpacesSelFileRef() *string { return &u.SpacesSelFile }

func (u *UI) MdRef() *codeview.MdViews { return &u.md }

func (u *UI) SetEditorSource(s uiview.EditorSource) { u.editorSrc = s }

func (u *UI) RunHost() uiview.RunHost { return u }

func (u *UI) DiffChanges(wt core.Worktree, pr int, branch bool, scope core.CommitScope) (gitdiff.Changes, uiview.ShipSource, bool) {
	var ch gitdiff.Changes
	ok := false
	src := shipview.SrcScope
	switch {
	case !scope.All() && u.history != nil:
		ch, ok = u.history.ScopeChanges(wt.ID, pr, scope)
	case branch && u.branches != nil && (u.changes == nil || u.BranchList(wt) != core.BranchUncommitted):
		ch, ok = u.branches.BranchChanges(wt.ID, u.BranchList(wt))
	case pr > 0 && u.pulls != nil:
		ch, ok = u.pulls.PRChanges(wt.ID, pr)
	case u.changes != nil:
		ch, ok = u.changes.Changes(wt.ID)
		src = shipview.SrcDraft
	}
	return ch, src, ok
}

func (u *UI) DiffFileContent(wt core.Worktree, f gitdiff.File, src uiview.ShipSource, scope core.CommitScope, base map[string]string) string {
	var hashes map[string]string
	if src == shipview.SrcDraft {
		if ins, ok := u.changes.Insights(wt.ID); ok {
			hashes = ins.Hashes
		}
	}
	return shipview.ShipContent(wt, f, src, scope, base, hashes)
}
