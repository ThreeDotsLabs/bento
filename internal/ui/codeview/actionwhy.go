package codeview

import (
	"fmt"
	"path"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/lang"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (v *EditorPane) ActionWhy(u *CodeView, st *EditorState, a keymap.Action) core.Notice {
	var can core.Notice
	say := func(why string) core.Notice {
		return core.Notice{Title: why, Line: core.NoticeLinePlain, Until: u.Now().Add(EditorBalloonTime)}
	}
	name := path.Base(st.Path)
	if st.Buf == nil {
		return say(name + " isn't shown as text")
	}
	if st.Rendered && !st.liveOn() && v.needsSource(st, a) {
		return say(name + " is shown rendered: Toggle Rendered Markdown shows its source")
	}
	switch a {
	case keymap.EditorReformat, keymap.EditorReformatFile:
		if why := u.formatWhy(st); u.LangSrc != nil || st.locked() {
			return say(why)
		}
		return say(noServerRuns(st))
	case keymap.EditorGotoSymbol:
		if u.LangSrc == nil && !IsMarkdownPath(st.Path) {
			return say(noServerRuns(st))
		}
		return can
	}
	if st.locked() && pastBlocks(a) {
		if st.rev != "" {
			return say(name + " is at a past revision here: choose Open Current File first")
		}
		return say(name + " is read-only here")
	}
	if why := v.changeWhy(st, a); why != "" {
		return say(why)
	}
	switch a {
	case keymap.EditorToggleRendered:
		if !core.IsMarkdownPath(st.Path) {
			return say("No Markdown file in front: open one in the editor first")
		}
	case keymap.EditorSave:
		if !st.Dirty() && !st.missing && !st.Conflict {
			return say(name + " has no unsaved edits")
		}
	case keymap.EditorZoomReset:
		if u.zoomsReading(st) {
			return say(u.readingSizeWhy())
		}
		return say(uiview.DefaultSizeWhy(u.State(), a))
	case keymap.EditCopy:
		if st.Rendered && (st.Doc == nil || st.Doc.MdSelectedText() == "") {
			return say("Nothing selected in " + name)
		}
	case keymap.EditorPinTab:
		if _, _, pane, ok := u.State().Pane(st.paneID); ok && pane.Pinned {
			return say(name + " is kept open already")
		}
	case keymap.EditorComment:
		if l := lang.ForPath(st.Path); l.LineComment == "" {
			return say(l.Name + " has no line comments")
		}
	case keymap.EditorAnnotate:
		if !st.blame.on && !v.canBlame(u, st) {
			if why := v.blameWhy(u, st); why != "" {
				return say(why)
			}
			return say("git has no history of " + name)
		}
	case keymap.MarkdownBold, keymap.MarkdownItalic, keymap.MarkdownStrike, keymap.MarkdownCode, keymap.MarkdownLink, keymap.MarkdownTask:
		if st.docFocused && st.Doc != nil && u.mdView(st) == core.MDSplit {
			return say("The keyboard is in the rendered side of " + name + ": click its source first")
		}
	case keymap.EditorUsages, keymap.EditorUsagesInFile, keymap.EditorDeclaration, keymap.EditorImplementation:
		if u.LangSrc == nil {
			return say(noServerRuns(st))
		}
		return u.serverOff(st, u.navWhy(st))
	case keymap.EditorShowDocs:
		if u.LangSrc == nil {
			return say(noServerRuns(st))
		}
		if st.docs.hasDocs(st) {
			return can
		}
		return u.serverOff(st, v.docsItem(u, st).Line)
	case keymap.ServerLog:
		switch s := u.LangStatus(st); {
		case s.Log != "":
		case s.Server == "" || s.State == "none":
			return say(noServerRuns(st))
		default:
			return say(s.Server + notStarted)
		}
	case keymap.CodeProblems:
		if u.LangSrc == nil {
			return say(noServerRuns(st))
		}
		if len(u.LangSrc.WorktreeDiagnostics(st.Wt, st.Path)) > 0 {
			return can
		}
		if s := u.LangStatus(st); s.Server != "" {
			return say(s.Server + noProblemsSaid)
		}
		return say(noServerHere)
	}
	return can
}

var onRendered = map[keymap.Action]bool{
	keymap.EditorSave: true, keymap.EditorFindNext: true, keymap.EditorFindPrev: true, keymap.EditorGotoLine: true, keymap.EditorGotoSymbol: true,
	keymap.EditorZoomIn: true, keymap.EditorZoomOut: true, keymap.EditorZoomReset: true, keymap.EditorSoftWrap: true,
	keymap.EditorToggleRendered: true, keymap.EditorToggleVim: true, keymap.EditorVimKeys: true, keymap.EditorPinTab: true,
	keymap.ServerLog: true, keymap.CodeProblems: true,
	keymap.MarkdownCopyPlain: true,
}

func (v *EditorPane) needsSource(st *EditorState, a keymap.Action) bool {
	info, _ := keymap.Lookup(a)
	switch {
	case info.Scope != keymap.Editor && info.Scope != keymap.Markdown:
		return false
	case a == keymap.EditorCommentLines:
		return st.Doc == nil || st.Doc.Md.hover.line < 0
	}
	return !onRendered[a]
}

func (v *EditorPane) changeWhy(st *EditorState, a keymap.Action) string {
	name := path.Base(st.Path)
	switch a {
	case keymap.EditorNextChange, keymap.EditorPrevChange, keymap.EditorRollbackLines:
	default:
		return ""
	}
	none := !st.vcs.ok || len(st.vcs.changes) == 0
	switch {
	case a != keymap.EditorRollbackLines && none:
		return name + " has no change to step to"
	case a == keymap.EditorRollbackLines && none:
		return name + " has no change to roll back"
	case a == keymap.EditorRollbackLines && !st.vcs.open && len(st.changesTouched()) == 0:
		return "No change selected in " + name + ": select its lines first"
	}
	return ""
}

const notStarted = " hasn't started, so it has said nothing"

const noServerHere = "bento runs no language server for this file"

const noProblemsSaid = " says no error or warning in what it has checked"

func noServerRuns(st *EditorState) string {
	return "No language server runs for " + path.Base(st.Path)
}

func (u *CodeView) serverOff(st *EditorState, why string) core.Notice {
	if why == "" {
		var can core.Notice
		return can
	}
	n := u.noServerNotice(st, u.LangStatus(st))
	return core.Notice{Title: why, Kind: n.Kind, Actions: n.Actions, Line: n.Line, Until: n.Until}
}

func (v *EditorPane) CopyShown(u *CodeView, st *EditorState) {
	if !st.Rendered {
		v.Copy(u, st)
		return
	}
	if st.Doc != nil {
		if text := st.Doc.MdSelectedText(); text != "" {
			u.SetPendingCopy(text)
		}
	}
}

func (v *EditorPane) SelectAllShown(st *EditorState) {
	switch {
	case !st.Rendered:
		st.SelectAll()
	case st.Doc != nil:
		st.Doc.mdSelectAll()
	}
}

func (v *DiffPane) ActionWhy(u *CodeView, wt core.Worktree, a keymap.Action) string {
	name := path.Base(v.Path)
	switch a {
	case keymap.NextChange, keymap.PreviousChange:
		if !v.hasChangeToStep() {
			return name + " has no change to step to"
		}
	case keymap.DiffExpandAll:
		if v.Md.On && v.canRender(u, v.Path) || v.Expanded() || v.folds() {
			return ""
		}
		return name + " has no unchanged lines folded"
	case keymap.NextUnseen, keymap.PreviousUnseen:
		for i := range v.live.rows {
			if v.live.unseen(i) {
				return ""
			}
		}
		return "No unseen change in this diff"
	case keymap.CommentOnLines:
		if len(v.Rows) == 0 {
			return name + " has no line to comment on"
		}
	case keymap.EditCopy:
		if !v.hasSelection() {
			return "Nothing selected in " + name
		}
	case keymap.DiffRevert:
		return v.revertWhy(name)
	case keymap.AgentBeside:
		if v.beside != "" {
			return ""
		}
		if id, start := u.defaultAgent(wt, v.Path); !start {
			if _, ok := u.State().Agent(id); ok {
				return ""
			}
		}
		return "No agent in " + wt.DisplayName() + ": start one there first"
	}
	return ""
}

func (v *DiffPane) hasSelection() bool {
	if v.Md.On {
		return v.Md.TextSel.On && v.Md.TextSel.a != v.Md.TextSel.b
	}
	return v.TextSel.On && v.TextSel.a != v.TextSel.b
}

func (v *DiffPane) hasChangeToStep() bool {
	if v.Md.Shown {
		return len(v.mdChangeStarts()) > 0
	}
	for i := range v.Rows {
		if v.hunkStart(i) {
			return true
		}
	}
	return false
}

func (v *DiffPane) folds() bool {
	for i := range v.Rows {
		if v.Rows[i].Kind == DiffFold {
			return true
		}
	}
	return false
}

func (v *DiffPane) revertWhy(name string) string {
	switch {
	case !v.ownChanges():
		return "Only uncommitted changes roll back: open a changed file from Commit first"
	case v.Diff.Binary:
		return name + " is binary: roll it back whole in Commit"
	case !v.on:
		return "This diff shows a part of " + name + "'s changes: show all of them to roll one back"
	case len(v.selectedBlocks()) > 0 || len(v.editBlocks()) > 0 || v.rowBlock(v.Hover) >= 0:
		return ""
	}
	for i := range v.Rows {
		if v.Rows[i].block >= 0 {
			return "No change selected in " + name + ": select its lines first"
		}
	}
	return name + " has no change to roll back"
}

func (st *EditorState) MarkForTest() string {
	version := uint64(0)
	if st.Buf != nil {
		version = st.Buf.Version()
	}
	page := ""
	if st.Doc != nil {
		page = st.Doc.MarkForTest()
	}
	return fmt.Sprint(page, version, st.Sels, st.Primary, st.Rendered, st.Find.Open, st.Find.Cur, st.replace, st.blame.on, st.docs != nil, st.nav != nil,
		st.format != nil, st.formatSaid.text, st.vcs.open, st.vcs.at, st.SavePending, st.nudged)
}

func (v *DiffPane) MarkForTest() string {
	return fmt.Sprint(v.Path, v.List.List.Position.First, v.Md.list.Position.First, v.Md.whole, v.Md.On, v.revealGen, v.beside, v.TextSel, v.Md.TextSel,
		v.edge, v.edgeDir, v.Unified, v.Find.Bar.Open)
}
