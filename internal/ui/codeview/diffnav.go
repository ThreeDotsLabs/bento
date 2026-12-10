package codeview

import (
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/lang"
)

var diffNavActions = map[keymap.Action]lang.Kind{
	keymap.EditorDeclaration:    lang.Definition,
	keymap.EditorImplementation: lang.Implementation,
	keymap.EditorUsages:         lang.References,
	keymap.EditorUsagesInFile:   lang.References,
}

type diffNav struct {
	code    EditorPane
	st      *EditorState
	want    *diffNavWant
	looking bool
}

type diffNavWant struct {
	wt        core.ID
	path      string
	kind      lang.Kind
	inFile    bool
	line, col int
	text      string
	fromDiff  bool
	said      bool
}

func (v *DiffPane) navPress(u *CodeView, gtx layout.Context, wt core.ID, sel string, l *gitdiff.Line, col int) {
	if u.LangSrc == nil || u.EditorSrc() == nil || v.doc != nil {
		return
	}
	v.navAt(u, wt, sel, l, col, lang.Definition, false)
	gtx.Execute(op.InvalidateCmd{})
}

func (v *DiffPane) navAt(u *CodeView, wt core.ID, sel string, l *gitdiff.Line, col int, kind lang.Kind, inFile bool) {
	if l.Kind == gitdiff.Removed || l.NewNo == 0 {
		u.editorSaid("Removed line", "The file no longer has it, so the language server cannot look it up.")
		return
	}
	v.nav.want = &diffNavWant{wt: wt, path: sel, kind: kind, inFile: inFile, line: l.NewNo - 1, col: col, text: l.Text, fromDiff: true}
	u.WakeAt(time.Now())
}

func (v *DiffPane) navKey(st *EditorState, a keymap.Action) {
	c := st.Caret()
	v.nav.want = &diffNavWant{wt: st.Wt, path: st.Path, kind: diffNavActions[a], inFile: a == keymap.EditorUsagesInFile, line: c.Line, col: c.Col}
}

func (v *DiffPane) navSession(u *CodeView, gtx layout.Context, wt core.Worktree, sel string) {
	n := &v.nav
	if u.LangSrc == nil || u.EditorSrc() == nil {
		return
	}
	if w := n.want; w != nil && (w.wt != wt.ID || w.path != sel) {
		n.want = nil
	}
	if n.want == nil {
		n.doneLooking(u)
	}
	if n.st != nil && (v.ed().St != nil || n.st.Wt != wt.ID || n.st.Path != sel) {
		n.close(u)
	}
	code, st := &v.ed().code, v.ed().St
	if st == nil {
		if n.st == nil && n.want == nil {
			return
		}
		if !n.read(u, wt.ID, sel) {
			return
		}
		code, st = &n.code, n.st
	}
	code.syncDocument(u, st, gtx)
	code.pollNav(u, st, wt, gtx)
	if n.want != nil {
		v.navSend(u, gtx, code, st)
	}
}

func (n *diffNav) read(u *CodeView, wt core.ID, sel string) bool {
	if n.st == nil {
		n.code.hosted = true
		n.st = &EditorState{Wt: wt, Path: sel, changed: map[int]bool{}, gotoSeen: -1}
		u.EditorSrc().WatchFile(wt, sel)
	}
	st := n.st
	text, version, state, msg := u.EditorSrc().ReadFile(wt, sel)
	switch state {
	case core.FileLoading:
		if n.want != nil {
			u.WakeAt(time.Now().Add(40 * time.Millisecond))
		}
		return st.Buf != nil
	case core.FileError, core.FileMissing:
		if n.want != nil {
			if msg == "" {
				msg = sel + " is not in the worktree."
			}
			u.editorSaid("Not in the file on disk", msg)
		}
		n.want = nil
		n.close(u)
		return false
	}
	if st.Buf != nil && st.diskVersion != version {
		want := n.want
		n.close(u)
		n.want = want
		return n.read(u, wt, sel)
	}
	if st.Buf == nil {
		st.Buf = buffer.New(text)
		st.loaded, st.diskVersion = true, version
		st.Sels = []buffer.Selection{buffer.Caret(buffer.Pos{})}
	}
	return true
}

func (n *diffNav) close(u *CodeView) {
	st := n.st
	n.st, n.want = nil, nil
	if st == nil {
		return
	}
	n.code.closeDocument(u, st)
	u.EditorSrc().UnwatchFile(st.Wt, st.Path)
}

func (v *DiffPane) navSend(u *CodeView, gtx layout.Context, code *EditorPane, st *EditorState) {
	n := &v.nav
	w := n.want
	if st.Buf == nil {
		u.WakeAt(gtx.Now.Add(40 * time.Millisecond))
		return
	}
	code.openDocument(u, st)
	switch s := u.LangStatus(st); s.State {
	case "ready", "loading":
	case "stopped":
		u.LangSrc.RestartServer(st.Wt, st.Path)
		fallthrough
	case "starting", "locating", "installing":
		if !w.said {
			w.said, n.looking = true, true
			u.Sink().Push(core.AddNotice{Notice: core.Notice{Title: "Looking for the " + w.kind.String(), Body: LangText(u.LangStatus(st)),
				Line: core.NoticeLineWaiting, Kind: core.LookingNoticeKind}})
		}
		u.WakeAt(gtx.Now.Add(100 * time.Millisecond))
		return
	default:
		n.want = nil
		n.doneLooking(u)
		u.noServer(st, s)
		return
	}
	n.want = nil
	n.doneLooking(u)
	line := w.line
	if w.fromDiff {
		found, ok := fileLine(st.Buf, w.line, w.text)
		if !ok {
			u.editorSaid("Not in the file on disk", "The worktree's file has no such line: this diff shows another version of it.")
			return
		}
		line = found
	}
	p := st.Buf.ClampPos(buffer.Pos{Line: line, Col: w.col})
	if st == n.st {
		st.SetCaret(p)
	}
	code.navigate(u, st, w.kind, p, w.inFile)
}

func fileLine(buf *buffer.Buffer, line int, text string) (found int, ok bool) {
	count := buf.LineCount()
	if line < count && buf.Line(line) == text {
		return line, true
	}
	for d := 1; d < count; d++ {
		if up := line - d; up >= 0 && up < count && buf.Line(up) == text {
			return up, true
		}
		if down := line + d; down < count && buf.Line(down) == text {
			return down, true
		}
	}
	return 0, false
}

func (n *diffNav) doneLooking(u *CodeView) {
	if !n.looking {
		return
	}
	n.looking = false
	for _, b := range u.State().Notices {
		if b.Kind == core.LookingNoticeKind {
			u.Sink().Push(core.DismissNotice{ID: b.ID})
		}
	}
}
