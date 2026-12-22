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
	it := menus.MenuItem{Id: id, Label: "Delete", Hint: u.Hint(hint), Of: hint, Danger: true, Disabled: len(paths) == 0, Action: open}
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

func (u *UI) deleteSelectedCommitFiles(wt core.Worktree) {
	if u.Commit.Sel.Active(string(wt.ID)) {
		u.DeleteCommitFiles(wt, shipview.FilesOf(u.Commit.SelectedRows(wt)))
		return
	}
	for _, r := range u.Commit.Rows {
		if r.Kind == shipview.RowFile && r.Path == wt.Changes.Selected {
			u.DeleteCommitFiles(wt, []gitdiff.File{r.File})
			return
		}
		if r.Kind != shipview.RowFile && r.Id == wt.Changes.Selected {
			u.DeleteCommitFiles(wt, r.Files)
			return
		}
	}
}

func (u *UI) DeleteTreeFiles(wt core.Worktree, files []uiview.PrFileRow) {
	v := u.Review()
	if !v.BranchFilesDeletable() {
		v = &u.Br
	}
	if !v.BranchFilesDeletable() {
		return
	}
	gf := make([]gitdiff.File, len(files))
	for i, f := range files {
		gf[i] = f.File
		gf[i].Path = f.Path
	}
	paths := shipview.OnDisk(gf)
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
