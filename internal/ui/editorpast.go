package ui

import (
	"cmp"
	"fmt"
	"path"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func pastRev(c gitdiff.BlameCommit, line int, before bool) *core.PastRev {
	return &core.PastRev{Commit: c.Hash, Path: c.Path, Previous: c.Previous, PreviousPath: c.PreviousPath, Summary: c.Summary, Before: before, Line: line}
}

func (u *UI) showCommitOf(wt core.Worktree, path string, c gitdiff.BlameCommit, line int) {
	u.sink.Push(core.ShowPast{WorktreeID: wt.ID, Path: path, Past: pastRev(c, line, false), Pin: true})
}

func pastBlocks(a keymap.Action) bool {
	switch a {
	case keymap.EditorSave, keymap.EditorDuplicate, keymap.EditorDeleteLine, keymap.EditorMoveLineUp, keymap.EditorMoveLineDown,
		keymap.EditorMoveStmtUp, keymap.EditorMoveStmtDown,
		keymap.EditorComment, keymap.EditorReplace, keymap.EditorCommentLines, keymap.EditorRollbackLines,
		keymap.EditorDeclaration, keymap.EditorImplementation, keymap.EditorUsages, keymap.EditorUsagesInFile,
		keymap.EditorToggleRendered, keymap.EditorPinTab, keymap.EditorToggleVim, keymap.EditorVimKeys,
		keymap.MarkdownBold, keymap.MarkdownItalic, keymap.MarkdownStrike, keymap.MarkdownCode, keymap.MarkdownLink, keymap.MarkdownTask:
		return true
	}
	return false
}

func (st *editorState) rootState() *editorState {
	if st.root != nil {
		return st.root
	}
	return st
}

func (v *editorPane) openPast(u *UI, st *editorState, p *editorState) {
	root := st.rootState()
	p.paneID, p.wt, p.root = root.paneID, root.wt, root
	p.changed, p.gotoSeen, p.menuLine = map[int]bool{}, -1, -1
	p.find.query.SingleLine, p.find.query.Submit = true, true
	p.hlPlain = u.state.Settings.Editor.MarkdownPlainSource
	p.hl = sourceHighlighter(p.path, p.hlPlain)
	p.wantFocus = 2
	root.past = p
	root.navPast = nil
}

func (v *editorPane) closePast(st *editorState) {
	root := st.rootState()
	if root.past == nil {
		return
	}
	root.past = nil
	root.navPast = nil
	root.wantFocus = 2
}

func (v *editorPane) leavePast(u *UI, st *editorState) {
	root := st.rootState()
	if root.navPast != nil {
		u.sink.Push(core.ShowPast{WorktreeID: root.wt, Path: root.path})
	}
	v.closePast(st)
}

func (v *editorPane) showCommit(u *UI, st *editorState, c gitdiff.BlameCommit, line int) {
	v.goPast(u, st, pastRev(c, line, false))
}

func (v *editorPane) annotatePrevious(u *UI, st *editorState, c gitdiff.BlameCommit, line int) {
	if c.Previous == "" {
		return
	}
	v.goPast(u, st, pastRev(c, line, true))
}

func (v *editorPane) goPast(u *UI, st *editorState, r *core.PastRev) {
	root := st.rootState()
	v.openPastRev(u, root, r)
	u.sink.Push(core.ShowPast{WorktreeID: root.wt, Path: root.path, Past: r})
}

func (v *editorPane) openPastRev(u *UI, root *editorState, r *core.PastRev) {
	var p *editorState
	if r.Before {
		p = &editorState{rev: r.Previous, path: r.PreviousPath, revLine: r.Line}
		p.revTitle = fmt.Sprintf("%s before %s “%s”", path.Base(cmp.Or(p.path, root.path)), shortHash(r.Commit), r.Summary)
		p.blame.on = true
	} else {
		p = &editorState{rev: r.Commit, path: r.Path, revCompare: true, revBase: r.Previous, revBasePath: r.PreviousPath, revLine: r.Line}
		p.revTitle = fmt.Sprintf("%s in %s “%s”", path.Base(cmp.Or(p.path, root.path)), shortHash(r.Commit), r.Summary)
	}
	if p.path == "" {
		p.path = root.path
	}
	v.openPast(u, root, p)
	root.navPast = r
}

func (v *editorPane) followPast(u *UI, st *editorState, pane core.Pane) {
	if pane.Past.Same(st.pastSeen) {
		return
	}
	st.pastSeen = pane.Past
	switch {
	case pane.Past.Same(st.navPast):
	case pane.Past == nil:
		if st.navPast != nil {
			v.closePast(st)
		}
	default:
		v.openPastRev(u, st, pane.Past)
	}
}

func (v *editorPane) baseText(u *UI, st *editorState) (string, bool) {
	if st.rev == "" {
		return u.editorSrc.HeadText(st.wt, st.path)
	}
	if st.theirs {
		return st.revBaseText, true
	}
	if !st.revCompare {
		return "", false
	}
	src := u.blameSrc()
	if st.revBase == "" || src == nil {
		return "", src != nil
	}
	text, ok, missing := src.RevText(st.wt, st.revBase, st.revBasePath)
	if !ok {
		return "", false
	}
	if missing {
		return "", true
	}
	return text, true
}

func (v *editorPane) layoutPast(u *UI, gtx layout.Context, p *editorState, wt core.Worktree) layout.Dimensions {
	src := u.blameSrc()
	if src == nil && !p.theirs {
		v.closePast(p)
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	strip := func(gtx layout.Context) layout.Dimensions {
		if p.theirs {
			return v.layoutTheirsStrip(u, gtx, p)
		}
		return u.stripBar(gtx, "editor:past", theme.TextDim, "Read-only · "+p.revTitle, []stripAction{
			{id: "editor:past-close", label: "Open Current File", primary: true, do: func() { v.leavePast(u, p) }},
		})
	}
	if p.theirs {
		if root := p.conflictOf; !root.conflict || root.conflictGone {
			v.closePast(p)
			return layout.Dimensions{Size: gtx.Constraints.Max}
		} else if root.conflictVer != p.revBase {
			v.showTheirs(u, root)
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}
	}
	if p.buf == nil {
		text, ok, _ := src.RevText(p.wt, p.rev, p.path)
		if !ok {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(strip),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return u.loadingHint(gtx, "Reading "+path.Base(p.path)+"…")
				}),
			)
		}
		p.buf = buffer.New(text)
		p.loaded = true
		p.savedVersion = p.buf.Version()
		line := min(max(p.revLine-1, 0), p.buf.LineCount()-1)
		p.sels = []buffer.Selection{buffer.Caret(buffer.Pos{Line: line})}
		p.pendingReveal, p.pendingCentre = true, true
		v.scheduleHighlight(p, gtx)
	}
	v.runHighlight(u, p, gtx)
	if p.theirs && p.revLine > 0 && p.vcs.ok {
		if len(p.vcs.changes) > 0 {
			c := p.vcs.changes[0]
			p.vcs.open, p.vcs.at = true, 0
			p.setCaret(buffer.Pos{Line: min(c.New0, p.buf.LineCount()-1)})
			p.pendingReveal, p.pendingCentre = true, true
		}
		p.revLine = 0
	}
	if p.revCompare && p.revLine > 0 && p.vcs.ok {
		if i := p.vcs.changeAt(p.revLine - 1); i >= 0 {
			p.vcs.open, p.vcs.at = true, i
		}
		p.revLine = 0
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(strip),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.layoutFindBar(u, gtx, p) }),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Max
			gtx.Constraints = layout.Exact(size)
			return v.layoutSource(u, gtx, p, wt, size)
		}),
	)
}
