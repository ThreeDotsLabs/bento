package ui

import (
	"fmt"
	"path"
	"time"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const conflictLit = 1500 * time.Millisecond

const conflictWhoWindow = time.Minute

type conflictCount struct {
	buf  uint64
	disk string
	ok   bool
}

func (v *editorPane) raiseConflict(u *UI, st *editorState, text, version string, gone bool) {
	if !st.conflict || st.conflictVer != version || st.conflictGone != gone {
		st.conflictWho = u.conflictWriter(st)
	}
	st.conflict, st.conflictGone, st.conflictText, st.conflictVer = true, gone, text, version
}

func (v *editorPane) dropConflict(st *editorState) {
	st.conflict, st.conflictGone, st.conflictText, st.conflictVer, st.conflictWho = false, false, "", "", ""
	st.conflictAsked = time.Time{}
	if p := st.past; p != nil && p.theirs {
		v.closePast(p)
	}
}

func (u *UI) conflictWriter(st *editorState) string {
	ag, ok := u.state.LastEditor(st.wt, st.path)
	if !ok || ag.EditedAt.IsZero() || u.now.Sub(ag.EditedAt) > conflictWhoWindow {
		return ""
	}
	return ag.Name
}

func (v *editorPane) checkDisk(u *UI, st *editorState) {
	if st.conflict || !st.dirty() {
		return
	}
	text, version, state, _ := u.editorSrc.ReadFile(st.wt, st.path)
	switch {
	case state == core.FileReady && version != st.diskVersion:
		st.missing = false
		v.raiseConflict(u, st, text, version, false)
	case state == core.FileMissing && !st.missing && version != st.diskVersion:
		st.missing, st.diskVersion = true, version
		v.raiseConflict(u, st, "", version, true)
	}
}

func (v *editorPane) askConflict(u *UI, st *editorState) {
	st.conflictAsked = u.now
	u.wakeAt(u.now.Add(conflictLit))
	active, _ := u.state.ActiveTab()
	if v.hosted {
		tab, ok := u.state.DiffTab(st.wt)
		if !ok || active.ID != tab.ID || u.diff.edit.st != st {
			u.sink.Push(core.SelectChange{WorktreeID: st.wt, Path: st.path, Open: true})
		}
		return
	}
	if tab := u.tabOfPane(st.paneID); tab != "" && tab != active.ID {
		u.sink.Push(core.SelectTab{ID: tab})
	}
}

func (st *editorState) conflictLit(now time.Time) bool {
	return !st.conflictAsked.IsZero() && now.Before(st.conflictAsked.Add(conflictLit))
}

func (st *editorState) conflictDiffers() int {
	at := conflictCount{buf: st.buf.Version(), disk: st.conflictVer, ok: true}
	if st.conflictCounted != at {
		st.conflictCounted = at
		st.conflictLines = len(buffer.LineMarks(buffer.SplitLines(st.conflictText), st.buf.Lines()))
	}
	return st.conflictLines
}

func (st *editorState) conflictSentence() string {
	if st.conflictGone {
		who := "This file was"
		if st.conflictWho != "" {
			who = st.conflictWho + " deleted this file: it was"
		}
		return who + " deleted while you had unsaved edits"
	}
	who := "This file changed on disk"
	if st.conflictWho != "" {
		who = st.conflictWho + " changed this file"
	}
	return fmt.Sprintf("%s while you had unsaved edits · %s", who, plural(st.conflictDiffers(), "line differs", "lines differ"))
}

func (v *editorPane) layoutConflict(u *UI, gtx layout.Context, st *editorState) layout.Dimensions {
	take := "Replace your text with the file on disk. ⌘Z brings your text back."
	keep := "Keep your text; the next save writes it over the file on disk. ⌘Z shows their text again."
	if st.conflictGone {
		take = "Leave the file deleted. Your text stays in this tab, and ⌘S writes it back."
		keep = "Keep your text; the next save writes the file again."
	}
	actions := []stripAction{
		{id: "editor:reload", label: "Take Theirs", tip: take, do: func() { v.takeTheirs(u, st, gtx) }},
		{id: "editor:keep", label: "Keep Mine", tip: keep, do: func() { v.keepMine(u, st, gtx) }},
	}
	if !st.conflictGone && !v.hosted {
		actions = append([]stripAction{{id: "editor:show-diff", label: "Show Diff",
			tip: "Show the file as it is on disk, marked where it differs from your text.",
			do:  func() { v.showTheirs(u, st) }}}, actions...)
	}
	return u.stripBarLit(gtx, "editor:conflict", theme.StatusColor(core.Working), st.conflictSentence(), actions, st.conflictLit(gtx.Now))
}

func (v *editorPane) takeTheirs(u *UI, st *editorState, gtx layout.Context) {
	if st.conflictGone {
		st.buf.MarkSaved()
		st.savedVersion = st.buf.Version()
		v.dropConflict(st)
		return
	}
	v.reload(u, st, gtx, st.conflictText, st.conflictVer)
}

func (v *editorPane) keepMine(u *UI, st *editorState, gtx layout.Context) {
	theirs, version, gone := st.conflictText, st.conflictVer, st.conflictGone
	v.dropConflict(st)
	st.diskVersion = version
	if gone {
		return
	}
	mine, sels, primary := st.buf.Text(), st.sels, st.primary
	edits := st.buf.Replace(theirs, sels)
	st.buf.MarkSaved()
	st.buf.Replace(mine, mapSelections(sels, edits, st.buf))
	st.buf.SetSelectionsAfter(sels)
	st.sels, st.primary = sels, primary
	st.lastEdit = gtx.Now
	v.scheduleHighlight(st, gtx)
}

func (v *editorPane) showTheirs(u *UI, st *editorState) {
	p := &editorState{rev: "disk", theirs: true, conflictOf: st, path: st.path, revCompare: true, revBase: st.conflictVer, revBaseText: st.buf.Text(), revLine: 1}
	p.revTitle = path.Base(st.path) + " as it is on disk, marked where it differs from your text"
	p.buf = buffer.New(st.conflictText)
	p.loaded = true
	p.savedVersion = p.buf.Version()
	p.sels = []buffer.Selection{buffer.Caret(buffer.Pos{})}
	v.openPast(u, st, p)
	p.hlAgain = true
}

func (v *editorPane) layoutTheirsStrip(u *UI, gtx layout.Context, p *editorState) layout.Dimensions {
	root := p.conflictOf
	return u.stripBar(gtx, "editor:theirs", theme.StatusColor(core.Working), "Read-only · "+p.revTitle, []stripAction{
		{id: "editor:theirs-back", label: "Back to Your Text", do: func() { v.closePast(p) }},
		{id: "editor:reload", label: "Take Theirs", tip: "Replace your text with this one. ⌘Z brings your text back.", do: func() { v.takeTheirs(u, root, gtx) }},
		{id: "editor:keep", label: "Keep Mine", tip: "Keep your text; the next save writes it over this one. ⌘Z shows this text again.", do: func() { v.keepMine(u, root, gtx) }},
	})
}
