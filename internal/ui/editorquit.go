package ui

import (
	"path"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type UnsavedFile struct {
	Worktree core.ID
	Path     string
	Text     string
}

func (u *UI) unsaved() []unsavedBuffer {
	var out []unsavedBuffer
	for _, st := range u.code.states {
		if st.dirty() {
			out = append(out, unsavedBuffer{&u.code, st})
		}
	}
	e := &u.diff.edit
	for _, st := range e.buffers() {
		if st.dirty() {
			out = append(out, unsavedBuffer{&e.code, st})
		}
	}
	slices.SortStableFunc(out, func(a, b unsavedBuffer) int { return strings.Compare(a.st.path, b.st.path) })
	return out
}

type unsavedBuffer struct {
	pane *editorPane
	st   *editorState
}

func (u *UI) UnsavedIn(wt core.ID) []string {
	var out []string
	for _, b := range u.unsaved() {
		st := b.st
		if st.wt != wt {
			continue
		}
		b.pane.followSave(u, st)
		if !st.dirty() || st.dropped && st.droppedAt == st.buf.Version() {
			continue
		}
		if len(out) == 0 || out[len(out)-1] != st.path {
			out = append(out, st.path)
		}
	}
	return out
}

func dontSave(bufs []unsavedBuffer) {
	for _, b := range bufs {
		b.st.dropped, b.st.droppedAt = true, b.st.buf.Version()
	}
}

func (u *UI) leaving() []unsavedBuffer {
	bufs := u.unsaved()
	if u.editorSrc == nil {
		return bufs
	}
	for _, b := range bufs {
		if !b.st.savePending {
			b.pane.checkDisk(u, b.st)
		}
	}
	return bufs
}

func (u *UI) LeaveNeedsAnswer() bool {
	off := u.state.Settings.Editor.Autosave == core.AutosaveOff
	needs := func(st *editorState) bool { return st != nil && st.dirty() && (off || st.conflict) }
	for _, st := range u.code.states {
		if needs(st) {
			return true
		}
	}
	e := &u.diff.edit
	if needs(e.st) {
		return true
	}
	return slices.ContainsFunc(e.held, needs)
}

func (u *UI) AskToLeave(restart bool, leave func()) {
	bufs := u.leaving()
	for _, b := range bufs {
		if !b.st.conflict {
			continue
		}
		b.pane.askConflict(u, b.st)
		u.editorNotice("bento is still open", path.Base(b.st.path)+" changed on disk while you had unsaved edits. Choose Take Theirs or Keep Mine on its strip, then quit again.")
		return
	}
	if len(bufs) == 0 || u.state.Settings.Editor.Autosave != core.AutosaveOff {
		leave()
		return
	}
	rows := make([]confirmRow, len(bufs))
	for i, b := range bufs {
		rows[i] = confirmRow{id: b.st.path, name: b.st.path}
	}
	verb, action := "quitting", "Save All"
	if restart {
		verb = "restarting"
	}
	if len(bufs) == 1 {
		action = "Save"
	}
	u.openConfirm(confirmSpec{
		title:   "Save " + plural(len(bufs), "file", "files") + " before " + verb + "?",
		message: "Autosave is off, so nothing was written since ⌘S.",
		list:    rows,
		action:  action,
		safe:    true,
		do:      leave,
		other:   "Don't Save",
		otherDo: func() { u.code.discard(bufs); leave() },
	})
}

func (v *editorPane) discard(bufs []unsavedBuffer) {
	v.discarded = map[*editorState]uint64{}
	for _, b := range bufs {
		v.discarded[b.st] = b.st.buf.Version()
	}
}

func (u *UI) LeaveSaves() []UnsavedFile {
	var out []UnsavedFile
	for _, b := range u.leaving() {
		if b.st.conflict {
			continue
		}
		if at, ok := u.code.discarded[b.st]; ok && at == b.st.buf.Version() {
			continue
		}
		out = append(out, UnsavedFile{Worktree: b.st.wt, Path: b.st.path, Text: b.st.buf.Text()})
	}
	return out
}
