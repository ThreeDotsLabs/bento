package codeview

import (
	"fmt"
	"path"
	"time"

	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const conflictLit = 1500 * time.Millisecond

const conflictWhoWindow = time.Minute

type conflictCount struct {
	buf  uint64
	disk string
	ok   bool
}

func (v *EditorPane) raiseConflict(u *CodeView, st *EditorState, text, version string, gone bool) {
	if !st.Conflict || st.conflictVer != version || st.conflictGone != gone {
		st.conflictWho = u.conflictWriter(st)
	}
	st.Conflict, st.conflictGone, st.conflictText, st.conflictVer = true, gone, text, version
}

func (v *EditorPane) dropConflict(st *EditorState) {
	st.Conflict, st.conflictGone, st.conflictText, st.conflictVer, st.conflictWho = false, false, "", "", ""
	st.conflictAsked = time.Time{}
	if p := st.past; p != nil && p.theirs {
		v.closePast(p)
	}
}

func (u *CodeView) conflictWriter(st *EditorState) string {
	ag, ok := u.State().LastEditor(st.Wt, st.Path)
	if !ok || ag.EditedAt.IsZero() || u.Now().Sub(ag.EditedAt) > conflictWhoWindow {
		return ""
	}
	return ag.Name
}

func (v *EditorPane) checkDisk(u *CodeView, st *EditorState) {
	if st.Conflict || !st.Dirty() {
		return
	}
	text, version, state, _ := u.EditorSrc().ReadFile(st.Wt, st.Path)
	switch {
	case state == core.FileReady && version != st.diskVersion:
		st.missing = false
		v.raiseConflict(u, st, text, version, false)
	case state == core.FileMissing && !st.missing && version != st.diskVersion:
		st.missing, st.diskVersion = true, version
		v.raiseConflict(u, st, "", version, true)
	}
}

func (v *EditorPane) AskConflict(u *CodeView, st *EditorState) {
	st.conflictAsked = u.Now()
	u.WakeAt(u.Now().Add(conflictLit))
	active, _ := u.State().ActiveTab()
	if v.hosted {
		tab, ok := u.State().DiffTab(st.Wt)
		if !ok || active.ID != tab.ID || u.DiffRef().Edit.St != st {
			u.Sink().Push(core.SelectChange{WorktreeID: st.Wt, Path: st.Path, Open: true})
		}
		return
	}
	if tab := u.tabOfPane(st.paneID); tab != "" && tab != active.ID {
		u.Sink().Push(core.SelectTab{ID: tab})
	}
}

func (st *EditorState) ConflictLit(now time.Time) bool {
	return !st.conflictAsked.IsZero() && now.Before(st.conflictAsked.Add(conflictLit))
}

func (st *EditorState) conflictDiffers() int {
	at := conflictCount{buf: st.Buf.Version(), disk: st.conflictVer, ok: true}
	if st.conflictCounted != at {
		st.conflictCounted = at
		st.conflictLines = len(buffer.LineMarks(buffer.SplitLines(st.conflictText), st.Buf.Lines()))
	}
	return st.conflictLines
}

func (st *EditorState) conflictSentence() string {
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
	return fmt.Sprintf("%s while you had unsaved edits · %s", who, kit.Plural(st.conflictDiffers(), "line differs", "lines differ"))
}

func (v *EditorPane) layoutConflict(u *CodeView, gtx layout.Context, st *EditorState) layout.Dimensions {
	take := keymap.Spell("Replace your text with the file on disk. ⌘Z brings your text back.")
	keep := keymap.Spell("Keep your text; the next save writes it over the file on disk. ⌘Z shows their text again.")
	if st.conflictGone {
		take = "Leave the file deleted. Your text stays in this tab, and " + u.Hint(keymap.EditorSave) + " writes it back."
		keep = "Keep your text; the next save writes the file again."
	}
	actions := []uiview.StripAction{
		{Id: "editor:reload", Label: "Take Theirs", Tip: take, Do: func() { v.takeTheirs(u, st, gtx) }},
		{Id: "editor:keep", Label: "Keep Mine", Tip: keep, Do: func() { v.keepMine(u, st, gtx) }},
	}
	if !st.conflictGone && !v.hosted {
		actions = append([]uiview.StripAction{{Id: "editor:show-diff", Label: "Show Diff",
			Tip: "Show the file as it is on disk, marked where it differs from your text.",
			Do:  func() { v.showTheirs(u, st) }}}, actions...)
	}
	return u.stripBarLit(gtx, "editor:conflict", theme.StatusColor(core.Working), st.conflictSentence(), actions, st.ConflictLit(gtx.Now))
}

func (v *EditorPane) takeTheirs(u *CodeView, st *EditorState, gtx layout.Context) {
	if st.conflictGone {
		st.Buf.MarkSaved()
		st.savedVersion = st.Buf.Version()
		v.dropConflict(st)
		return
	}
	v.reload(u, st, gtx, st.conflictText, st.conflictVer)
}

func (v *EditorPane) keepMine(u *CodeView, st *EditorState, gtx layout.Context) {
	theirs, version, gone := st.conflictText, st.conflictVer, st.conflictGone
	v.dropConflict(st)
	st.diskVersion = version
	if gone {
		return
	}
	mine, sels, primary := st.Buf.Text(), st.Sels, st.Primary
	edits := st.Buf.Replace(theirs, sels)
	st.Buf.MarkSaved()
	st.Buf.Replace(mine, mapSelections(sels, edits, st.Buf))
	st.Buf.SetSelectionsAfter(sels)
	st.Sels, st.Primary = sels, primary
	st.lastEdit = gtx.Now
	v.scheduleHighlight(st, gtx)
}

func (v *EditorPane) showTheirs(u *CodeView, st *EditorState) {
	p := &EditorState{rev: "disk", theirs: true, conflictOf: st, Path: st.Path, revCompare: true, revBase: st.conflictVer, revBaseText: st.Buf.Text(), revLine: 1}
	p.revTitle = path.Base(st.Path) + " as it is on disk, marked where it differs from your text"
	p.Buf = buffer.New(st.conflictText)
	p.loaded = true
	p.savedVersion = p.Buf.Version()
	p.Sels = []buffer.Selection{buffer.Caret(buffer.Pos{})}
	v.openPast(u, st, p)
	p.HlAgain = true
}

func (v *EditorPane) layoutTheirsStrip(u *CodeView, gtx layout.Context, p *EditorState) layout.Dimensions {
	root := p.conflictOf
	return u.stripBar(gtx, "editor:theirs", theme.StatusColor(core.Working), "Read-only · "+p.revTitle, []uiview.StripAction{
		{Id: "editor:theirs-back", Label: "Back to Your Text", Do: func() { v.closePast(p) }},
		{Id: "editor:reload", Label: "Take Theirs", Tip: keymap.Spell("Replace your text with this one. ⌘Z brings your text back."), Do: func() { v.takeTheirs(u, root, gtx) }},
		{Id: "editor:keep", Label: "Keep Mine", Tip: keymap.Spell("Keep your text; the next save writes it over this one. ⌘Z shows this text again."), Do: func() { v.keepMine(u, root, gtx) }},
	})
}
