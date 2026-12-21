package codeview

import (
	"image"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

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
	docs      bool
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
	v.nav.want = &diffNavWant{wt: st.Wt, path: st.Path, kind: diffNavActions[a], inFile: a == keymap.EditorUsagesInFile, line: c.Line, col: c.Col, docs: a == keymap.EditorShowDocs}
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
	code.pollDocs(u, gtx, st)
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
			u.editorSaid("Not in the file on disk", "This line isn't in the current file; the diff shows another version.")
			return
		}
		line = found
	}
	p := st.Buf.ClampPos(buffer.Pos{Line: line, Col: w.col})
	if st == n.st {
		st.SetCaret(p)
	}
	if w.docs {
		word := st.Buf.WordAt(p)
		if word.Empty() && p.Col > 0 {
			word = st.Buf.WordAt(buffer.Pos{Line: p.Line, Col: p.Col - 1})
		}
		if word.Empty() {
			u.editorSaid("Click a name first", "The caret is on no name.")
			return
		}
		code.askDocs(u, st, word, true)
		return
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

func (v *DiffPane) docsHost() (*EditorPane, *EditorState) {
	if e := v.ed(); e.St != nil {
		return &e.code, e.St
	}
	return &v.nav.code, v.nav.st
}

func (v *DiffPane) deferWait(u *CodeView, gtx layout.Context, side core.ThreadSide, l *gitdiff.Line, height int) {
	code, st := v.docsHost()
	if st == nil || st.Buf == nil || side == core.SideOld || l.Kind == gitdiff.Removed || l.NewNo == 0 {
		return
	}
	box, _, at, ok := code.waitBox(u, gtx, st, image.Pt(gtx.Dp(docsMaxWidth), gtx.Dp(200)))
	if !ok || at.Line >= st.Buf.LineCount() || at.Line != l.NewNo-1 || st.Buf.Line(at.Line) != l.Text {
		return
	}
	x := v.ColX(cellsOfRunes(l.Text, at.Col))
	rec := op.Record(gtx.Ops)
	off := op.Offset(image.Pt(x, height+gtx.Dp(2))).Push(gtx.Ops)
	box.Add(gtx.Ops)
	off.Pop()
	op.Defer(gtx.Ops, rec.Stop())
}

func (v *DiffPane) deferDocs(u *CodeView, gtx layout.Context, side core.ThreadSide, l *gitdiff.Line, height int) {
	code, st := v.docsHost()
	if st == nil || st.docs == nil || !st.docs.done || st.docs.hover.Text == "" || side == core.SideOld {
		return
	}
	d := st.docs
	if l.Kind == gitdiff.Removed || l.NewNo == 0 || st.Buf == nil || d.word.Start.Line >= st.Buf.LineCount() || st.Buf.Line(d.word.Start.Line) != l.Text {
		return
	}
	if e := v.ed(); e.St == st {
		if !e.takes(side, l) || st.Caret().Line != d.word.Start.Line {
			return
		}
	} else if !v.caretOn(side, l) {
		return
	}
	wt, _ := u.State().Worktree(st.Wt)
	box, dims := code.popupBox(u, gtx, st, wt, gtx.Dp(docsMaxWidth), gtx.Dp(unit.Dp(docsMaxLines*20+120)), nil, d)
	x := v.ColX(cellsOfRunes(l.Text, d.word.Start.Col))
	rec := op.Record(gtx.Ops)
	off := op.Offset(image.Pt(x, height+gtx.Dp(2))).Push(gtx.Ops)
	area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &d.tag)
	pointer.CursorDefault.Add(gtx.Ops)
	box.Add(gtx.Ops)
	area.Pop()
	off.Pop()
	op.Defer(gtx.Ops, rec.Stop())
}
