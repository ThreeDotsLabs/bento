package codeview

import (
	"fmt"
	"path"
	"reflect"
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *CodeView) CloseTab(tab core.Tab) {
	u.CloseTabs([]core.Tab{tab}, core.CloseTab{ID: tab.ID})
}

func (u *CodeView) CloseTabNow(tab core.Tab) {
	u.CloseTabs([]core.Tab{tab}, core.CloseTab{ID: tab.ID, Now: true})
}

func (u *CodeView) CloseOtherTabs(wt core.Worktree, keep core.Tab) {
	others := make([]core.Tab, 0, len(wt.Tabs))
	for _, t := range wt.Tabs {
		if t.ID != keep.ID {
			others = append(others, t)
		}
	}
	u.CloseTabs(others, core.CloseOtherTabs{ID: keep.ID})
}

func (u *CodeView) CloseAllTabs(wt core.Worktree) {
	u.CloseTabs(wt.Tabs, core.CloseAllTabs{WorktreeID: wt.ID})
}

func (u *CodeView) CloseTabs(tabs []core.Tab, cmd core.Command) {
	u.closeGuarded(tabs, nil, cmd)
}

func (u *CodeView) CloseWorktrees(wts []core.Worktree, cmd core.Command) {
	var tabs []core.Tab
	ids := make([]core.ID, 0, len(wts))
	for _, wt := range wts {
		tabs = append(tabs, wt.Tabs...)
		ids = append(ids, wt.ID)
	}
	u.LetChildrenGo(ids...)
	u.closeGuarded(tabs, ids, cmd)
}

func (u *CodeView) closeGuarded(tabs []core.Tab, gone []core.ID, cmd core.Command) {
	var dirty []*EditorState
	for _, tab := range tabs {
		switch tab.Kind() {
		case core.PaneDiff:
			if _, wt, _, ok := u.State().Pane(tab.Active().ID); ok {
				gone = append(gone, wt.ID)
			}
		case core.PaneEditor:
			st, ok := u.Code.States[tab.Active().ID]
			if !ok || !st.Dirty() {
				continue
			}
			if u.Unanswered(st) {
				u.SelectTab(tab.ID)
				u.Code.AskConflict(u, st)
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
	quiet := make([]UnsavedBuffer, 0, len(diffs))
	for _, st := range diffs {
		quiet = append(quiet, UnsavedBuffer{&u.DiffRef().Edit.code, st})
	}
	all := make([]UnsavedBuffer, 0, len(dirty)+len(quiet))
	for _, st := range dirty {
		all = append(all, UnsavedBuffer{&u.Code, st})
	}
	all = append(all, quiet...)
	if len(dirty) > 0 && u.State().Settings.Editor.Autosave == core.AutosaveOff {
		spec := uiview.ConfirmSpec{
			Title:   "Save " + path.Base(dirty[0].Path) + "?",
			Message: "Autosave is off, so nothing was written since " + u.Hint(keymap.EditorSave) + ".",
			Action:  "Save",
			Safe:    true,
			Native:  true,
			Do:      func() { u.saveThenSend(all, cmd) },
			Other:   "Don't Save",
			OtherDo: func() {
				dontSave(all[:len(dirty)])
				u.saveThenSend(quiet, cmd)
			},
		}
		if len(dirty) > 1 {
			spec.Title, spec.Action = fmt.Sprintf("Save %d files?", len(dirty)), "Save All"
			for _, st := range dirty {
				spec.List = append(spec.List, uiview.ConfirmRow{Id: st.Path, Name: st.Path})
			}
		}
		u.OpenConfirm(spec)
		return
	}
	u.saveThenSend(all, cmd)
}

type PendingClose struct {
	bufs []UnsavedBuffer
	cmds []core.Command
	verb string
}

const closePoll = 30 * time.Millisecond

func (u *CodeView) saveThenSend(bufs []UnsavedBuffer, cmds ...core.Command) {
	u.SaveThen("closed", bufs, cmds)
}

func (u *CodeView) SaveThen(verb string, bufs []UnsavedBuffer, cmds []core.Command) {
	for _, b := range bufs {
		if !b.Pane.save(u, b.St) {
			u.NotDone(b.St, verb)
			return
		}
	}
	c := &PendingClose{bufs: bufs, cmds: cmds, verb: verb}
	if u.settleClose(c) {
		return
	}
	for _, w := range u.Closes {
		if reflect.DeepEqual(w.cmds, c.cmds) {
			return
		}
	}
	u.Closes = append(u.Closes, c)
	u.WakeAt(u.Now().Add(closePoll))
}

func (u *CodeView) CloseUnsaved() {
	c := u.GaveUp
	if c == nil {
		return
	}
	u.GaveUp = nil
	dontSave(c.bufs)
	for _, cmd := range c.cmds {
		u.Sink().Push(cmd)
	}
}

func (u *CodeView) settleClose(c *PendingClose) bool {
	waiting := false
	for _, b := range c.bufs {
		st := b.St
		if msg := b.Pane.landSave(u, st); msg != "" {
			u.GaveUp = c
			u.Sink().Push(core.AddNotice{Notice: core.Notice{
				Title: "Could not save " + path.Base(st.Path), Line: core.NoticeLineFailed,
				Body:    msg + ". Nothing was " + c.verb + ", so your text is not lost.",
				Actions: []core.NoticeAction{{Label: "Close Without Saving", Cmd: core.CloseUnsaved{}, Plain: true}},
			}})
			return true
		}
		switch {
		case st.SavePending:
			waiting = true
		case st.SaveErr != "":
			return true
		case st.Dirty():
			if !b.Pane.save(u, st) {
				u.NotDone(st, c.verb)
				return true
			}
			waiting = true
		}
	}
	if waiting {
		return false
	}
	for _, cmd := range c.cmds {
		u.Sink().Push(cmd)
	}
	return true
}

func (u *CodeView) TickCloses() {
	if len(u.Closes) == 0 {
		return
	}
	u.Closes = slices.DeleteFunc(u.Closes, u.settleClose)
	if len(u.Closes) > 0 {
		u.WakeAt(u.Now().Add(closePoll))
	}
}

func (u *CodeView) notClosed(st *EditorState) { u.NotDone(st, "closed") }

func (u *CodeView) NotDone(st *EditorState, verb string) {
	u.editorKept(path.Base(st.Path)+" was not "+verb, "It changed on disk while you had unsaved edits. Resolve the conflict banner above first.")
}

func (u *CodeView) diffBuffersOf(wts []core.ID) (bufs []*EditorState, ok bool) {
	e := &u.DiffRef().Edit
	for _, st := range e.buffers() {
		if !st.Dirty() || !slices.Contains(wts, st.Wt) {
			continue
		}
		if u.Unanswered(st) {
			e.code.AskConflict(u, st)
			u.notClosed(st)
			return nil, false
		}
		bufs = append(bufs, st)
	}
	return bufs, true
}

func (u *CodeView) UnansweredAmong(tabs []core.Tab, wts []core.ID) bool {
	for _, tab := range tabs {
		if tab.Kind() != core.PaneEditor {
			continue
		}
		st, ok := u.Code.States[tab.Active().ID]
		if ok && st.Dirty() && u.Unanswered(st) {
			u.SelectTab(tab.ID)
			u.Code.AskConflict(u, st)
			u.notClosed(st)
			return true
		}
	}
	_, ok := u.diffBuffersOf(wts)
	return !ok
}

func (u *CodeView) SaveBuffers(tabs []core.Tab, wts []core.ID) {
	for _, tab := range tabs {
		if tab.Kind() != core.PaneEditor {
			continue
		}
		if st, ok := u.Code.States[tab.Active().ID]; ok && st.Dirty() {
			u.Code.save(u, st)
		}
	}
	if diffs, ok := u.diffBuffersOf(wts); ok {
		for _, st := range diffs {
			u.DiffRef().Edit.code.save(u, st)
		}
	}
}

func (u *CodeView) Unanswered(st *EditorState) bool {
	if st.Conflict {
		return true
	}
	if u.EditorSrc() == nil || st.SavePending {
		return false
	}
	_, version, state, _ := u.EditorSrc().ReadFile(st.Wt, st.Path)
	return state == core.FileReady && version != st.diskVersion
}

func (u *CodeView) EditorTabDirty(tab core.Tab) bool {
	if u.State().Settings.Editor.NoModifiedMark {
		return false
	}
	if tab.Kind() == core.PaneDiff {
		st := u.DiffRef().Edit.St
		return st != nil && st.Dirty()
	}
	if tab.Kind() != core.PaneEditor {
		return false
	}
	st, ok := u.Code.States[tab.Active().ID]
	return ok && st.Dirty()
}
