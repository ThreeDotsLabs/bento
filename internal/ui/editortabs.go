package ui

import (
	"fmt"
	"path"
	"reflect"
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (u *UI) closeTab(tab core.Tab) {
	u.closeTabs([]core.Tab{tab}, core.CloseTab{ID: tab.ID})
}

func (u *UI) closeTabNow(tab core.Tab) {
	u.closeTabs([]core.Tab{tab}, core.CloseTab{ID: tab.ID, Now: true})
}

func (u *UI) closeOtherTabs(wt core.Worktree, keep core.Tab) {
	others := make([]core.Tab, 0, len(wt.Tabs))
	for _, t := range wt.Tabs {
		if t.ID != keep.ID {
			others = append(others, t)
		}
	}
	u.closeTabs(others, core.CloseOtherTabs{ID: keep.ID})
}

func (u *UI) closeAllTabs(wt core.Worktree) {
	u.closeTabs(wt.Tabs, core.CloseAllTabs{WorktreeID: wt.ID})
}

func (u *UI) closeTabs(tabs []core.Tab, cmd core.Command) {
	u.closeGuarded(tabs, nil, cmd)
}

func (u *UI) closeWorktrees(wts []core.Worktree, cmd core.Command) {
	var tabs []core.Tab
	ids := make([]core.ID, 0, len(wts))
	for _, wt := range wts {
		tabs = append(tabs, wt.Tabs...)
		ids = append(ids, wt.ID)
	}
	u.letChildrenGo(ids...)
	u.closeGuarded(tabs, ids, cmd)
}

func (u *UI) closeGuarded(tabs []core.Tab, gone []core.ID, cmd core.Command) {
	var dirty []*editorState
	for _, tab := range tabs {
		switch tab.Kind() {
		case core.PaneDiff:
			if _, wt, _, ok := u.state.Pane(tab.Active().ID); ok {
				gone = append(gone, wt.ID)
			}
		case core.PaneEditor:
			st, ok := u.code.states[tab.Active().ID]
			if !ok || !st.dirty() {
				continue
			}
			if u.unanswered(st) {
				u.selectTab(tab.ID)
				u.code.askConflict(u, st)
				u.notClosed(st)
				return
			}
			dirty = append(dirty, st)
		}
	}
	diffs, ok := u.diffBuffersOf(gone)
	if !ok {
		return
	}
	quiet := make([]unsavedBuffer, 0, len(diffs))
	for _, st := range diffs {
		quiet = append(quiet, unsavedBuffer{&u.diff.edit.code, st})
	}
	all := make([]unsavedBuffer, 0, len(dirty)+len(quiet))
	for _, st := range dirty {
		all = append(all, unsavedBuffer{&u.code, st})
	}
	all = append(all, quiet...)
	if len(dirty) > 0 && u.state.Settings.Editor.Autosave == core.AutosaveOff {
		spec := confirmSpec{
			title:   "Save " + path.Base(dirty[0].path) + "?",
			message: "Autosave is off, so nothing was written since ⌘S.",
			action:  "Save",
			safe:    true,
			do:      func() { u.saveThenSend(all, cmd) },
			other:   "Don't Save",
			otherDo: func() {
				dontSave(all[:len(dirty)])
				u.saveThenSend(quiet, cmd)
			},
		}
		if len(dirty) > 1 {
			spec.title, spec.action = fmt.Sprintf("Save %d files?", len(dirty)), "Save All"
			for _, st := range dirty {
				spec.list = append(spec.list, confirmRow{id: st.path, name: st.path})
			}
		}
		u.openConfirm(spec)
		return
	}
	u.saveThenSend(all, cmd)
}

type pendingClose struct {
	bufs []unsavedBuffer
	cmds []core.Command
	verb string
}

const closePoll = 30 * time.Millisecond

func (u *UI) saveThenSend(bufs []unsavedBuffer, cmds ...core.Command) {
	u.saveThen("closed", bufs, cmds)
}

func (u *UI) saveThen(verb string, bufs []unsavedBuffer, cmds []core.Command) {
	for _, b := range bufs {
		if !b.pane.save(u, b.st) {
			u.notDone(b.st, verb)
			return
		}
	}
	c := &pendingClose{bufs: bufs, cmds: cmds, verb: verb}
	if u.settleClose(c) {
		return
	}
	for _, w := range u.closes {
		if reflect.DeepEqual(w.cmds, c.cmds) {
			return
		}
	}
	u.closes = append(u.closes, c)
	u.wakeAt(u.now.Add(closePoll))
}

func (u *UI) closeUnsaved() {
	c := u.gaveUp
	if c == nil {
		return
	}
	u.gaveUp = nil
	dontSave(c.bufs)
	for _, cmd := range c.cmds {
		u.sink.Push(cmd)
	}
}

func (u *UI) settleClose(c *pendingClose) bool {
	waiting := false
	for _, b := range c.bufs {
		st := b.st
		if msg := b.pane.landSave(u, st); msg != "" {
			u.gaveUp = c
			u.sink.Push(core.AddNotice{Notice: core.Notice{
				Title: "Could not save " + path.Base(st.path), Info: true,
				Body:    msg + ". Nothing was " + c.verb + ", so your text is not lost.",
				Actions: []core.NoticeAction{{Label: "Close Without Saving", Cmd: core.CloseUnsaved{}, Plain: true}},
			}})
			return true
		}
		switch {
		case st.savePending:
			waiting = true
		case st.saveErr != "":
			return true
		case st.dirty():
			if !b.pane.save(u, st) {
				u.notDone(st, c.verb)
				return true
			}
			waiting = true
		}
	}
	if waiting {
		return false
	}
	for _, cmd := range c.cmds {
		u.sink.Push(cmd)
	}
	return true
}

func (u *UI) tickCloses() {
	if len(u.closes) == 0 {
		return
	}
	u.closes = slices.DeleteFunc(u.closes, u.settleClose)
	if len(u.closes) > 0 {
		u.wakeAt(u.now.Add(closePoll))
	}
}

func (u *UI) notClosed(st *editorState) { u.notDone(st, "closed") }

func (u *UI) notDone(st *editorState, verb string) {
	u.editorNotice(path.Base(st.path)+" was not "+verb, "It changed on disk while you had unsaved edits. Answer the strip above its text first.")
}

func (u *UI) diffBuffersOf(wts []core.ID) (bufs []*editorState, ok bool) {
	e := &u.diff.edit
	for _, st := range e.buffers() {
		if !st.dirty() || !slices.Contains(wts, st.wt) {
			continue
		}
		if u.unanswered(st) {
			e.code.askConflict(u, st)
			u.notClosed(st)
			return nil, false
		}
		bufs = append(bufs, st)
	}
	return bufs, true
}

func (u *UI) unansweredAmong(tabs []core.Tab, wts []core.ID) bool {
	for _, tab := range tabs {
		if tab.Kind() != core.PaneEditor {
			continue
		}
		st, ok := u.code.states[tab.Active().ID]
		if ok && st.dirty() && u.unanswered(st) {
			u.selectTab(tab.ID)
			u.code.askConflict(u, st)
			u.notClosed(st)
			return true
		}
	}
	_, ok := u.diffBuffersOf(wts)
	return !ok
}

func (u *UI) saveBuffers(tabs []core.Tab, wts []core.ID) {
	for _, tab := range tabs {
		if tab.Kind() != core.PaneEditor {
			continue
		}
		if st, ok := u.code.states[tab.Active().ID]; ok && st.dirty() {
			u.code.save(u, st)
		}
	}
	if diffs, ok := u.diffBuffersOf(wts); ok {
		for _, st := range diffs {
			u.diff.edit.code.save(u, st)
		}
	}
}

func (u *UI) unanswered(st *editorState) bool {
	if st.conflict {
		return true
	}
	if u.editorSrc == nil || st.savePending {
		return false
	}
	_, version, state, _ := u.editorSrc.ReadFile(st.wt, st.path)
	return state == core.FileReady && version != st.diskVersion
}

func (u *UI) editorTabDirty(tab core.Tab) bool {
	if u.state.Settings.Editor.NoModifiedMark {
		return false
	}
	if tab.Kind() == core.PaneDiff {
		st := u.diff.edit.st
		return st != nil && st.dirty()
	}
	if tab.Kind() != core.PaneEditor {
		return false
	}
	st, ok := u.code.states[tab.Active().ID]
	return ok && st.dirty()
}
