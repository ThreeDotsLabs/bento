package codeview

import (
	"path"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type UnsavedFile struct {
	Worktree core.ID
	Path     string
	Text     string
}

func (u *CodeView) Unsaved() []UnsavedBuffer {
	var out []UnsavedBuffer
	for _, st := range u.Code.States {
		if st.Dirty() {
			out = append(out, UnsavedBuffer{&u.Code, st})
		}
	}
	e := &u.DiffRef().Edit
	for _, st := range e.buffers() {
		if st.Dirty() {
			out = append(out, UnsavedBuffer{&e.code, st})
		}
	}
	slices.SortStableFunc(out, func(a, b UnsavedBuffer) int { return strings.Compare(a.St.Path, b.St.Path) })
	return out
}

type UnsavedBuffer struct {
	Pane *EditorPane
	St   *EditorState
}

func (u *CodeView) UnsavedIn(wt core.ID) []string {
	var out []string
	for _, b := range u.Unsaved() {
		st := b.St
		if st.Wt != wt {
			continue
		}
		b.Pane.followSave(u, st)
		if !st.Dirty() || st.dropped && st.droppedAt == st.Buf.Version() {
			continue
		}
		if len(out) == 0 || out[len(out)-1] != st.Path {
			out = append(out, st.Path)
		}
	}
	return out
}

func (u *CodeView) UnsavedFile(wt core.ID) (file string, kept bool) {
	off := u.State().Settings.Editor.Autosave == core.AutosaveOff
	for _, b := range u.Unsaved() {
		if b.St.Wt == wt && !kept {
			file, kept = b.St.Path, off || b.St.Conflict
		}
	}
	return file, kept
}

func dontSave(bufs []UnsavedBuffer) {
	for _, b := range bufs {
		b.St.dropped, b.St.droppedAt = true, b.St.Buf.Version()
	}
}

func (u *CodeView) leaving() []UnsavedBuffer {
	bufs := u.Unsaved()
	if u.EditorSrc() == nil {
		return bufs
	}
	for _, b := range bufs {
		if !b.St.SavePending {
			b.Pane.checkDisk(u, b.St)
		}
	}
	return bufs
}

func (u *CodeView) LeaveNeedsAnswer() bool {
	off := u.State().Settings.Editor.Autosave == core.AutosaveOff
	needs := func(st *EditorState) bool { return st != nil && st.Dirty() && (off || st.Conflict) }
	for _, st := range u.Code.States {
		if needs(st) {
			return true
		}
	}
	e := &u.DiffRef().Edit
	if needs(e.St) {
		return true
	}
	return slices.ContainsFunc(e.held, needs)
}

func (u *CodeView) AskToLeave(restart bool, leave func()) {
	bufs := u.leaving()
	for _, b := range bufs {
		if !b.St.Conflict {
			continue
		}
		b.Pane.AskConflict(u, b.St)
		u.editorKept("bento is still open", path.Base(b.St.Path)+" changed on disk while you had unsaved edits. Choose Take Theirs or Keep Mine on its strip, then quit again.")
		return
	}
	if len(bufs) == 0 || u.State().Settings.Editor.Autosave != core.AutosaveOff {
		leave()
		return
	}
	rows := make([]uiview.ConfirmRow, len(bufs))
	for i, b := range bufs {
		rows[i] = uiview.ConfirmRow{Id: b.St.Path, Name: b.St.Path}
	}
	verb, action := "quitting", "Save All"
	if restart {
		verb = "restarting"
	}
	if len(bufs) == 1 {
		action = "Save"
	}
	u.OpenConfirm(uiview.ConfirmSpec{
		Title:   "Save " + kit.Plural(len(bufs), "file", "files") + " before " + verb + "?",
		Message: "Autosave is off, so nothing was written since " + u.Hint(keymap.EditorSave) + ".",
		List:    rows,
		Action:  action,
		Safe:    true,
		Native:  true,
		Do:      leave,
		Other:   "Don't Save",
		OtherDo: func() { u.Code.discard(bufs); leave() },
	})
}

func (v *EditorPane) discard(bufs []UnsavedBuffer) {
	v.discarded = map[*EditorState]uint64{}
	for _, b := range bufs {
		v.discarded[b.St] = b.St.Buf.Version()
	}
}

func (u *CodeView) LeaveSaves() []UnsavedFile {
	var out []UnsavedFile
	for _, b := range u.leaving() {
		if b.St.Conflict {
			continue
		}
		if at, ok := u.Code.discarded[b.St]; ok && at == b.St.Buf.Version() {
			continue
		}
		out = append(out, UnsavedFile{Worktree: b.St.Wt, Path: b.St.Path, Text: b.St.Buf.Text()})
	}
	return out
}
