package codeview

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
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func pastRev(c gitdiff.BlameCommit, line int, before bool) *core.PastRev {
	return &core.PastRev{Commit: c.Hash, Path: c.Path, Previous: c.Previous, PreviousPath: c.PreviousPath, Summary: c.Summary, Before: before, Line: line}
}

func (u *CodeView) showCommitOf(wt core.Worktree, path string, c gitdiff.BlameCommit, line int) {
	u.Sink().Push(core.ShowPast{WorktreeID: wt.ID, Path: path, Past: pastRev(c, line, false), Pin: true})
}

func pastBlocks(a keymap.Action) bool {
	switch a {
	case keymap.EditorSave, keymap.EditorDuplicate, keymap.EditorDeleteLine, keymap.EditorMoveLineUp, keymap.EditorMoveLineDown,
		keymap.EditorMoveStmtUp, keymap.EditorMoveStmtDown,
		keymap.EditorComment, keymap.EditorReplace, keymap.EditorCommentLines, keymap.EditorRollbackLines,
		keymap.EditorReformat, keymap.EditorReformatFile, keymap.EditorShowDocs,
		keymap.EditorDeclaration, keymap.EditorImplementation, keymap.EditorUsages, keymap.EditorUsagesInFile,
		keymap.EditorToggleRendered, keymap.EditorPinTab, keymap.EditorToggleVim, keymap.EditorVimKeys,
		keymap.MarkdownBold, keymap.MarkdownItalic, keymap.MarkdownStrike, keymap.MarkdownCode, keymap.MarkdownLink, keymap.MarkdownTask:
		return true
	}
	return false
}

func (st *EditorState) locked() bool { return st.rev != "" || st.readOnly }

func (st *EditorState) rootState() *EditorState {
	if st.root != nil {
		return st.root
	}
	return st
}

func (v *EditorPane) openPast(u *CodeView, st *EditorState, p *EditorState) {
	root := st.rootState()
	p.paneID, p.Wt, p.root = root.paneID, root.Wt, root
	p.changed, p.gotoSeen, p.menuLine = map[int]bool{}, -1, -1
	p.Find.Query.SingleLine, p.Find.Query.Submit = true, true
	p.hlPlain = u.State().Settings.Editor.MarkdownPlainSource
	p.hl = sourceHighlighter(p.Path, p.hlPlain)
	p.wantFocus = 2
	root.past = p
	root.navPast = nil
}

func (v *EditorPane) closePast(st *EditorState) {
	root := st.rootState()
	if root.past == nil {
		return
	}
	root.past = nil
	root.navPast = nil
	root.wantFocus = 2
}

func (v *EditorPane) leavePast(u *CodeView, st *EditorState) {
	root := st.rootState()
	if root.navPast != nil {
		u.Sink().Push(core.ShowPast{WorktreeID: root.Wt, Path: root.Path})
	}
	v.closePast(st)
}

func (v *EditorPane) showCommit(u *CodeView, st *EditorState, c gitdiff.BlameCommit, line int) {
	v.goPast(u, st, pastRev(c, line, false))
}

func (v *EditorPane) annotatePrevious(u *CodeView, st *EditorState, c gitdiff.BlameCommit, line int) {
	if c.Previous == "" {
		return
	}
	v.goPast(u, st, pastRev(c, line, true))
}

func (v *EditorPane) goPast(u *CodeView, st *EditorState, r *core.PastRev) {
	root := st.rootState()
	v.openPastRev(u, root, r)
	u.Sink().Push(core.ShowPast{WorktreeID: root.Wt, Path: root.Path, Past: r})
}

func (v *EditorPane) openPastRev(u *CodeView, root *EditorState, r *core.PastRev) {
	var p *EditorState
	if r.Before {
		p = &EditorState{rev: r.Previous, Path: r.PreviousPath, revLine: r.Line}
		p.revTitle = fmt.Sprintf("%s before %s “%s”", path.Base(cmp.Or(p.Path, root.Path)), ShortHash(r.Commit), r.Summary)
		p.blame.on = true
	} else {
		p = &EditorState{rev: r.Commit, Path: r.Path, revCompare: true, revBase: r.Previous, revBasePath: r.PreviousPath, revLine: r.Line}
		p.revTitle = fmt.Sprintf("%s in %s “%s”", path.Base(cmp.Or(p.Path, root.Path)), ShortHash(r.Commit), r.Summary)
	}
	if p.Path == "" {
		p.Path = root.Path
	}
	v.openPast(u, root, p)
	root.navPast = r
}

func (v *EditorPane) followPast(u *CodeView, st *EditorState, pane core.Pane) {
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

func (v *EditorPane) baseText(u *CodeView, st *EditorState) (string, bool) {
	if st.rev == "" {
		return u.EditorSrc().HeadText(st.Wt, st.Path)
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
	text, ok, missing := src.RevText(st.Wt, st.revBase, st.revBasePath)
	if !ok {
		return "", false
	}
	if missing {
		return "", true
	}
	return text, true
}

func (v *EditorPane) layoutPast(u *CodeView, gtx layout.Context, p *EditorState, wt core.Worktree) layout.Dimensions {
	src := u.blameSrc()
	if src == nil && !p.theirs {
		v.closePast(p)
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	strip := func(gtx layout.Context) layout.Dimensions {
		if p.theirs {
			return v.layoutTheirsStrip(u, gtx, p)
		}
		return u.stripBar(gtx, "editor:past", theme.TextDim, "Read-only · "+p.revTitle, []uiview.StripAction{
			{Id: "editor:past-close", Label: "Open Current File", Primary: true, Do: func() { v.leavePast(u, p) }},
		})
	}
	if p.theirs {
		if root := p.conflictOf; !root.Conflict || root.conflictGone {
			v.closePast(p)
			return layout.Dimensions{Size: gtx.Constraints.Max}
		} else if root.conflictVer != p.revBase {
			v.showTheirs(u, root)
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}
	}
	if p.Buf == nil {
		text, ok, _ := src.RevText(p.Wt, p.rev, p.Path)
		if !ok {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(strip),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return u.LoadingHint(gtx, "Reading "+path.Base(p.Path)+"…", u.readLoad(p.Wt, "git is reading", path.Base(p.Path)+" as it was", "load/file-past"))
				}),
			)
		}
		p.Buf = buffer.New(text)
		p.loaded = true
		p.savedVersion = p.Buf.Version()
		line := min(max(p.revLine-1, 0), p.Buf.LineCount()-1)
		p.Sels = []buffer.Selection{buffer.Caret(buffer.Pos{Line: line})}
		p.PendingReveal, p.PendingCentre = true, true
		v.scheduleHighlight(p, gtx)
	}
	v.runHighlight(u, p, gtx)
	if p.theirs && p.revLine > 0 && p.vcs.ok {
		if len(p.vcs.changes) > 0 {
			c := p.vcs.changes[0]
			p.vcs.open, p.vcs.at = true, 0
			p.SetCaret(buffer.Pos{Line: min(c.New0, p.Buf.LineCount()-1)})
			p.PendingReveal, p.PendingCentre = true, true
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
