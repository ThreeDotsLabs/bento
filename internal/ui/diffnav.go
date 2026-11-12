package ui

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
	code editorPane
	st   *editorState
	want *diffNavWant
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

func (v *diffPane) navPress(u *UI, gtx layout.Context, wt core.ID, sel string, l *gitdiff.Line, col int) {
	if u.langSrc == nil || u.editorSrc == nil || v.doc != nil {
		return
	}
	if l.Kind == gitdiff.Removed || l.NewNo == 0 {
		u.editorNotice("Removed line", "The file no longer has it, so the language server cannot look it up.")
		return
	}
	v.nav.want = &diffNavWant{wt: wt, path: sel, kind: lang.Definition, line: l.NewNo - 1, col: col, text: l.Text, fromDiff: true}
	gtx.Execute(op.InvalidateCmd{})
}

func (v *diffPane) navKey(st *editorState, a keymap.Action) {
	c := st.caret()
	v.nav.want = &diffNavWant{wt: st.wt, path: st.path, kind: diffNavActions[a], inFile: a == keymap.EditorUsagesInFile, line: c.Line, col: c.Col}
}

func (v *diffPane) navSession(u *UI, gtx layout.Context, wt core.Worktree, sel string) {
	n := &v.nav
	if u.langSrc == nil || u.editorSrc == nil {
		return
	}
	if w := n.want; w != nil && (w.wt != wt.ID || w.path != sel) {
		n.want = nil
	}
	if n.st != nil && (v.edit.st != nil || n.st.wt != wt.ID || n.st.path != sel) {
		n.close(u)
	}
	code, st := &v.edit.code, v.edit.st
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

func (n *diffNav) read(u *UI, wt core.ID, sel string) bool {
	if n.st == nil {
		n.code.hosted = true
		n.st = &editorState{wt: wt, path: sel, changed: map[int]bool{}, gotoSeen: -1}
		u.editorSrc.WatchFile(wt, sel)
	}
	st := n.st
	text, version, state, msg := u.editorSrc.ReadFile(wt, sel)
	switch state {
	case core.FileLoading:
		if n.want != nil {
			u.wakeAt(time.Now().Add(40 * time.Millisecond))
		}
		return st.buf != nil
	case core.FileError, core.FileMissing:
		if n.want != nil {
			if msg == "" {
				msg = sel + " is not in the worktree."
			}
			u.editorNotice("Not in the file on disk", msg)
		}
		n.want = nil
		n.close(u)
		return false
	}
	if st.buf != nil && st.diskVersion != version {
		want := n.want
		n.close(u)
		n.want = want
		return n.read(u, wt, sel)
	}
	if st.buf == nil {
		st.buf = buffer.New(text)
		st.loaded, st.diskVersion = true, version
		st.sels = []buffer.Selection{buffer.Caret(buffer.Pos{})}
	}
	return true
}

func (n *diffNav) close(u *UI) {
	st := n.st
	n.st, n.want = nil, nil
	if st == nil {
		return
	}
	n.code.closeDocument(u, st)
	u.editorSrc.UnwatchFile(st.wt, st.path)
}

func (v *diffPane) navSend(u *UI, gtx layout.Context, code *editorPane, st *editorState) {
	n := &v.nav
	w := n.want
	if st.buf == nil {
		u.wakeAt(gtx.Now.Add(40 * time.Millisecond))
		return
	}
	code.openDocument(u, st)
	switch s := u.langStatus(st); s.State {
	case "ready", "loading":
	case "starting", "locating", "installing":
		if !w.said {
			w.said = true
			u.editorNotice("Looking for the "+w.kind.String(), langText(s))
		}
		u.wakeAt(gtx.Now.Add(100 * time.Millisecond))
		return
	default:
		n.want = nil
		u.editorNotice("No language server", langText(s))
		return
	}
	n.want = nil
	line := w.line
	if w.fromDiff {
		found, ok := fileLine(st.buf, w.line, w.text)
		if !ok {
			u.editorNotice("Not in the file on disk", "The worktree's file has no such line: this diff shows another version of it.")
			return
		}
		line = found
	}
	p := st.buf.ClampPos(buffer.Pos{Line: line, Col: w.col})
	if st == n.st {
		st.setCaret(p)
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
