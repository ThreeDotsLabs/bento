package ui

import (
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/codeview"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) trashFiles(wt core.ID, paths []string, do func(), after core.Command) {
	if len(paths) == 0 {
		return
	}
	cmds := []core.Command{core.DeleteTreeFiles{WorktreeID: wt, Paths: paths}}
	if u.state.RemEnvFileWhy(core.FileOpDelete, wt, wt) != "" {
		u.sink.Push(cmds[0])
		return
	}
	if after != nil {
		cmds = append(cmds, after)
	}
	u.sendDelete(wt, paths, do, cmds)
}

func (u *UI) sendDelete(wt core.ID, paths []string, do func(), cmds []core.Command) {
	u.sendGuarded("deleted", wt, paths, do, cmds)
}

func (u *UI) sendGuarded(verb string, wt core.ID, paths []string, do func(), cmds []core.Command) {
	u.sendGuardedOf(verb, func(st *codeview.EditorState) bool {
		return st.Wt == wt && slices.ContainsFunc(paths, func(p string) bool { return core.Under(st.Path, p) })
	}, do, cmds)
}

func (u *UI) sendGuardedOf(verb string, of func(*codeview.EditorState) bool, do func(), cmds []core.Command) {
	var bufs []codeview.UnsavedBuffer
	for _, b := range u.Unsaved() {
		st := b.St
		if !of(st) {
			continue
		}
		if u.Unanswered(st) {
			b.Pane.AskConflict(&u.CodeView, st)
			u.NotDone(st, verb)
			return
		}
		bufs = append(bufs, b)
	}
	if do != nil {
		do()
	}
	u.SaveThen(verb, bufs, cmds)
}

func (u *UI) DeleteItem(id string, hint keymap.Action, wt core.ID, paths []string, open func()) menus.MenuItem {
	it := menus.MenuItem{Id: id, Label: "Delete", Hint: u.Hint(hint), Of: hint, Danger: true, Action: open}
	if len(paths) == 0 {
		it = it.Unless("not on disk")
	}
	return greyOnRemEnv(it, u.state.RemEnvFileWhy(core.FileOpDelete, wt, wt))
}

func (u *UI) DeleteCommitFiles(wt core.Worktree, files []gitdiff.File) {
	paths := shipview.OnDisk(files)
	var after core.Command
	if slices.Contains(paths, wt.Changes.Selected) {
		if next, ok := u.Commit.FileAfter(paths); ok {
			after = core.SelectChange{WorktreeID: wt.ID, Path: next, Open: !u.state.Settings.ChangesPreviewOff}
		}
	}
	u.trashFiles(wt.ID, paths, nil, after)
}

func (u *UI) commitFilesToDelete(wt core.Worktree) []gitdiff.File {
	if u.Commit.Sel.Active(string(wt.ID)) {
		return shipview.FilesOf(u.Commit.SelectedRows(wt))
	}
	for _, r := range u.Commit.Rows {
		if r.Kind == shipview.RowFile && r.Path == wt.Changes.Selected {
			return []gitdiff.File{r.File}
		}
		if r.Kind != shipview.RowFile && r.Id == wt.Changes.Selected {
			return r.Files
		}
	}
	return nil
}

func (u *UI) deleteSelectedCommitFiles(wt core.Worktree) {
	u.DeleteCommitFiles(wt, u.commitFilesToDelete(wt))
}

func (u *UI) deletableTree() *shipview.PullsView {
	for _, v := range []*shipview.PullsView{u.Review(), &u.Br} {
		if v.BranchFilesDeletable() {
			return v
		}
	}
	return nil
}

func (u *UI) deleteTreeFilesWhy(wt core.ID, files []uiview.PrFileRow) string {
	if u.deletableTree() == nil {
		return "These files are another branch's: only this worktree's own are deleted here"
	}
	if len(u.DeletableFiles(wt, rowFiles(files))) == 0 {
		return "What is selected in the Branch tree is deleted already"
	}
	return ""
}

func rowFiles(files []uiview.PrFileRow) []gitdiff.File {
	out := make([]gitdiff.File, len(files))
	for i, f := range files {
		out[i] = f.File
		out[i].Path = f.Path
	}
	return out
}

func (u *UI) DeletableFiles(wt core.ID, files []gitdiff.File) []string {
	return slices.DeleteFunc(shipview.OnDisk(files), func(p string) bool { return u.goneFromDisk(wt, p) })
}

func (u *UI) DeleteTreeFiles(wt core.Worktree, files []uiview.PrFileRow) {
	v := u.deletableTree()
	if v == nil {
		return
	}
	paths := u.DeletableFiles(wt.ID, rowFiles(files))
	var after core.Command
	if slices.Contains(paths, v.Src.Selected(wt)) {
		for _, f := range v.Files {
			if !slices.Contains(paths, f.Path) && f.Mark != core.Reviewed {
				after = v.Src.SelectCmd(wt.ID, f.Path, true)
				break
			}
		}
	}
	u.trashFiles(wt.ID, paths, nil, after)
}
