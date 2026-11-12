package ui

import (
	"fmt"
	"path"
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

func onDisk(files []gitdiff.File) []string {
	var out []string
	for _, f := range files {
		if f.Kind != gitdiff.Deleted {
			out = append(out, f.Path)
		}
	}
	return out
}

func (u *UI) askDelete(wt core.ID, paths []string, what string, do func(), after core.Command) {
	if len(paths) == 0 {
		return
	}
	cmds := []core.Command{core.DeleteTreeFiles{WorktreeID: wt, Paths: paths}}
	if after != nil {
		cmds = append(cmds, after)
	}
	send := func() { u.sendDelete(wt, paths, do, cmds) }
	if u.state.Settings.Editor.DeleteNoConfirm {
		send()
		return
	}
	title := fmt.Sprintf("Delete %s?", path.Base(paths[0]))
	message := fmt.Sprintf("The %s goes to the Trash; Undo brings it back.", what)
	if len(paths) > 1 {
		title = fmt.Sprintf("Delete %s?", plural(len(paths), "file", "files"))
		message = "The files go to the Trash; Undo brings them back."
	}
	u.openConfirm(confirmSpec{
		title:   title,
		message: message,
		action:  "Delete",
		do:      send,
		dontAsk: func() {
			s := u.state.Settings.Editor
			s.DeleteNoConfirm = true
			u.sink.Push(core.SetEditorSettings{Editor: s})
		},
	})
}

func (u *UI) sendDelete(wt core.ID, paths []string, do func(), cmds []core.Command) {
	var bufs []unsavedBuffer
	for _, b := range u.unsaved() {
		st := b.st
		if st.wt != wt || !slices.ContainsFunc(paths, func(p string) bool { return core.Under(st.path, p) }) {
			continue
		}
		if u.unanswered(st) {
			b.pane.askConflict(u, st)
			u.notDone(st, "deleted")
			return
		}
		bufs = append(bufs, b)
	}
	if do != nil {
		do()
	}
	u.saveThen("deleted", bufs, cmds)
}

func (u *UI) deleteLabel(name string) string {
	if u.state.Settings.Editor.DeleteNoConfirm {
		return name
	}
	return name + "…"
}

func (u *UI) openDeleteFiles(wt core.Worktree, paths []string, after core.Command) {
	u.askDelete(wt.ID, paths, "file", nil, after)
}

func (u *UI) deleteItem(id string, hint keymap.Action, paths []string, open func()) menuItem {
	return menuItem{id: id, label: u.deleteLabel("Delete"), hint: u.hint(hint), danger: true, disabled: len(paths) == 0, action: open}
}

func (u *UI) deleteCommitFiles(wt core.Worktree, files []gitdiff.File) {
	paths := onDisk(files)
	var after core.Command
	if slices.Contains(paths, wt.Changes.Selected) {
		if next, ok := u.commit.fileAfter(paths); ok {
			after = core.SelectChange{WorktreeID: wt.ID, Path: next, Open: !u.state.Settings.ChangesPreviewOff}
		}
	}
	u.openDeleteFiles(wt, paths, after)
}

func (u *UI) deleteSelectedCommitFiles(wt core.Worktree) {
	if u.commit.sel.active(string(wt.ID)) {
		u.deleteCommitFiles(wt, filesOf(u.commit.selectedRows(wt)))
		return
	}
	for _, r := range u.commit.rows {
		if r.kind == rowFile && r.path == wt.Changes.Selected {
			u.deleteCommitFiles(wt, []gitdiff.File{r.file})
			return
		}
		if r.kind != rowFile && r.id == wt.Changes.Selected {
			u.deleteCommitFiles(wt, r.files)
			return
		}
	}
}

func (v *commitView) fileAfter(paths []string) (string, bool) {
	last := -1
	for i, r := range v.rows {
		if r.kind == rowFile && slices.Contains(paths, r.path) {
			last = i
		}
	}
	if last < 0 {
		return "", false
	}
	for _, r := range v.rows[last+1:] {
		if r.kind == rowFile && !slices.Contains(paths, r.path) {
			return r.path, true
		}
	}
	return "", false
}

func (v *pullsView) branchFilesDeletable() bool { return v.src.branch || v.src.carry }

func (u *UI) deleteTreeFiles(wt core.Worktree, files []prFileRow) {
	v := &u.prs
	if !v.branchFilesDeletable() {
		return
	}
	gf := make([]gitdiff.File, len(files))
	for i, f := range files {
		gf[i] = f.file
		gf[i].Path = f.path
	}
	paths := onDisk(gf)
	var after core.Command
	if slices.Contains(paths, v.src.selected(wt)) {
		for _, f := range v.files {
			if !slices.Contains(paths, f.path) && f.mark != core.Reviewed {
				after = v.src.selectCmd(wt.ID, f.path, true)
				break
			}
		}
	}
	u.openDeleteFiles(wt, paths, after)
}
