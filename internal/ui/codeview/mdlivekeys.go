package codeview

import (
	"image"
	"math"
	"path"
	"slices"

	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

func (v *EditorPane) handleLiveKey(u *CodeView, gtx layout.Context, st *EditorState, wt core.Worktree, e key.Event) {
	l := st.live
	l.sync()
	if v.altArmed && (e.Name == key.NameUpArrow || e.Name == key.NameDownArrow) && e.Modifiers.Contain(key.ModAlt) {
		v.liveLeaves(u, st, leftCarets)
		return
	}
	a, ok := u.MatchInText(e, EditorScopes(st)...)
	if keymap.InsertEdit(e) == keymap.InsertCopy {
		a, ok = keymap.EditCopy, true
	}
	if ok {
		if v.liveAction(u, gtx, st, a) {
			u.CountAction(a, analytics.Shortcut)
			return
		}
		v.handleRenderedKey(u, gtx, st, wt, e)
		return
	}
	raw := e
	e = keymap.AsMacEditing(e)
	if !l.liveKey(v, u, gtx, wt, e) {
		v.handleRenderedKey(u, gtx, st, wt, raw)
	}
}

func (v *EditorPane) liveAction(u *CodeView, gtx layout.Context, st *EditorState, a keymap.Action) bool {
	switch a {
	case keymap.EditCopy:
		v.Copy(u, st)
		return true
	case keymap.MarkdownCopyPlain:
		v.copyPlain(u, st)
		return true
	case keymap.EditSelectAll:
		st.SelectAll()
		return true
	case keymap.EditorDuplicate, keymap.EditorDeleteLine, keymap.EditorMoveLineUp, keymap.EditorMoveStmtUp, keymap.EditorMoveLineDown, keymap.EditorMoveStmtDown,
		keymap.EditorExtendSel, keymap.EditorShrinkSel:
		v.liveLineEdit(u, st, a, gtx.Now)
		return true
	case keymap.MarkdownBold, keymap.MarkdownItalic, keymap.MarkdownStrike, keymap.MarkdownCode, keymap.MarkdownLink, keymap.MarkdownTask:
		v.liveStyle(u, st, a, gtx.Now)
		return true
	case keymap.EditorGotoLine:
		u.OpenGotoLine()
		return true
	case keymap.EditorReplace:
		v.liveLeaves(u, st, leftReplace)
		return true
	case keymap.EditorSelectNext, keymap.EditorUnselectLast, keymap.EditorSelectAllOcc, keymap.EditorCloneCaretUp, keymap.EditorCloneCaretDown:
		v.liveLeaves(u, st, leftCarets)
		return true
	case keymap.EditorCommentLines:
		v.liveLeaves(u, st, leftComment)
		return true
	case keymap.EditorZoomIn:
		u.zoomReading(1)
		return true
	case keymap.EditorZoomOut:
		u.zoomReading(-1)
		return true
	case keymap.EditorZoomReset:
		u.zoomReading(0)
		return true
	case keymap.EditorNextChange, keymap.EditorPrevChange, keymap.EditorRollbackLines, keymap.EditorAnnotate:
		v.liveLeaves(u, st, leftChanges)
		return true
	}
	return false
}

type liveLeft int

const (
	leftReplace liveLeft = iota
	leftCarets
	leftComment
	leftChanges
)

func (v *EditorPane) liveLeaves(u *CodeView, st *EditorState, what liveLeft) {
	file := path.Base(st.Path)
	say := func(title, body string) {
		if !u.balloonShows(title, body) {
			u.editorSaid(title, body)
		}
	}
	switch what {
	case leftReplace:
		say("Replace works in Source", "To replace in "+file+", pick Source in the bar above.")
	case leftCarets:
		say("Live has one caret", "For several carets in "+file+", pick Source in the bar above.")
	case leftComment:
		say("Comments are in Rendered and Source", "To comment on "+file+", pick Rendered or Source in the bar above.")
	case leftChanges:
		say("Changes and blame are in Source", "To see them in "+file+", pick Source in the bar above.")
	}
}

func (u *CodeView) balloonShows(title, body string) bool {
	title, body = core.PlaceWords(title), core.PlaceWords(body)
	return slices.ContainsFunc(u.State().Notices, func(n core.Notice) bool {
		return n.Title == title && n.Body == body && !n.Hidden && (n.Held || n.Until.IsZero() || u.Now().Before(n.Until))
	})
}

func (l *mdLive) liveKey(v *EditorPane, u *CodeView, gtx layout.Context, wt core.Worktree, e key.Event) bool {
	shift, alt, cmd := e.Modifiers.Contain(key.ModShift), e.Modifiers.Contain(key.ModAlt), e.Modifiers.Contain(key.ModCommand)
	if e.Modifiers.Contain(key.ModCtrl) && !cmd {
		switch e.Name {
		case "A":
			e.Name = key.NameHome
		case "E":
			e.Name = key.NameEnd
		}
	}
	dir := 1
	switch e.Name {
	case key.NameLeftArrow, key.NameUpArrow, key.NameHome, key.NamePageUp:
		dir = -1
	}
	switch e.Name {
	case key.NameLeftArrow, key.NameRightArrow, key.NameUpArrow, key.NameDownArrow, key.NameHome, key.NameEnd, key.NamePageUp, key.NamePageDown:
	case key.NameSpace:
		return true
	case key.NameEscape:
		v.escape(u, gtx, l.st)
		return true
	default:
		return v.liveEditKey(u, l.st, e, gtx.Now)
	}
	l.ready()
	l.reveal = true
	if shift && !l.selected() {
		l.fromCaret()
	}
	l.extend = shift
	defer func() { l.extend = false }()
	if r := l.sel().Range(); !shift && !cmd && !alt && !r.Empty() && (e.Name == key.NameLeftArrow || e.Name == key.NameRightArrow) {
		l.goal = -1
		if l.setCaret(r.Start); dir > 0 {
			l.setCaret(r.End)
		}
		return true
	}
	vertical := e.Name == key.NameUpArrow || e.Name == key.NameDownArrow
	switch {
	case vertical && cmd && dir < 0:
		if _, t, ok := l.next(-1, buffer.Pos{}, 1); ok {
			l.setCaret(t.from)
		}
	case vertical && cmd:
		l.toEnd()
	case vertical:
		l.moveRow(u, gtx, wt, dir)
		return true
	case e.Name == key.NamePageUp || e.Name == key.NamePageDown:
		l.movePage(u, gtx, wt, dir)
		return true
	case cmd || e.Name == key.NameHome || e.Name == key.NameEnd:
		l.moveEdge(u, gtx, wt, dir)
	default:
		l.moveAcross(dir, alt)
	}
	l.goal = -1
	return true
}

func (l *mdLive) seenKey(gtx layout.Context, e key.Event) {
	name := key.NameCtrl
	if keymap.Shortcut() == key.ModCommand {
		name = key.NameCommand
	}
	if e.Name == name {
		l.held = e.State == key.Press
		l.over(gtx, l.overLine, l.overAt)
	}
}

func (l *mdLive) ready() {
	if l.placed && len(l.st.Sels) > 1 {
		l.st.Sels, l.st.Primary = []buffer.Selection{l.sel()}, 0
	}
	l.sync()
}

func (l *mdLive) stopIn(row int, t liveText, dir int) buffer.Pos {
	r := &l.pane.Md.rows[row]
	switch {
	case t.kind == liveClosed && (r.Kind == MdRowTable || r.Kind == MdRowCode) && (dir > 0 && !r.First || dir < 0 && !r.last):
		return buffer.Pos{Line: r.from - 1}
	case dir > 0:
		return t.from
	}
	return t.to
}

func (l *mdLive) toEnd() { l.setCaret(l.endPos()) }

func (l *mdLive) moveAcross(dir int, word bool) {
	row, t, p, ok := l.caret()
	if !ok {
		return
	}
	t = t.plain()
	p = t.snap(l.st.Buf, p)
	step := t.step
	if word {
		step = t.word
	}
	if q, moved := step(l.st.Buf, p, dir); moved {
		l.setCaret(q)
		if !l.extend {
			l.trail = liveTrail{at: q, ver: l.ver, spans: t.left(p, q)}
		}
		return
	}
	if _, t, ok = l.next(row, t.from, dir); !ok {
		return
	}
	l.setCaret(t.from)
	if dir < 0 {
		l.setCaret(t.to)
	}
}

func (l *mdLive) moveEdge(u *CodeView, gtx layout.Context, wt core.Worktree, dir int) {
	row, t, p, ok := l.caret()
	if !ok {
		return
	}
	g, _, ok := l.geom(u, gtx, wt, row, t)
	if !ok {
		return
	}
	_, line := g.l.place(g.view(l.st.Buf).offset(p))
	from, to := g.l.lineEnds(line)
	switch {
	case dir < 0:
		l.setCaret(t.land(g.view(l.st.Buf).pos(from)))
	case line >= len(g.l.Lines)-1:
		l.setCaret(t.to)
	default:
		l.setCaret(t.land(g.view(l.st.Buf).pos(to)))
	}
}

func (l *mdLive) moveRow(u *CodeView, gtx layout.Context, wt core.Worktree, dir int) {
	row, t, p, ok := l.caret()
	if !ok {
		return
	}
	g, _, ok := l.geom(u, gtx, wt, row, t)
	if !ok {
		return
	}
	x, line := g.l.place(g.view(l.st.Buf).offset(p))
	if l.goal < 0 {
		l.goal = x + g.left()
	}
	if to := line + dir; to >= 0 && to < len(g.l.Lines) {
		l.setCaret(t.land(g.view(l.st.Buf).pos(g.l.near(to, l.goal-g.left()))))
		return
	}
	if row, next, ok := l.next(row, t.start(), dir); ok {
		l.enter(u, gtx, wt, row, next, dir)
		return
	}
	l.setCaret(t.to)
	if dir < 0 {
		l.setCaret(t.start())
	}
}

func (l *mdLive) enter(u *CodeView, gtx layout.Context, wt core.Worktree, row int, t liveText, dir int) {
	if t.kind == liveClosed {
		if dir > 0 {
			l.into(u, gtx, wt, t.from)
		} else {
			l.into(u, gtx, wt, t.to)
		}
		return
	}
	g, _, ok := l.geom(u, gtx, wt, row, t)
	if !ok {
		l.setCaret(t.from)
		return
	}
	line := 0
	if dir < 0 {
		line = max(len(g.l.Lines)-1, 0)
	}
	l.setCaret(g.t.land(g.view(l.st.Buf).pos(g.l.near(line, max(l.goal, 0)-g.left()))))
}

func (l *mdLive) movePage(u *CodeView, gtx layout.Context, wt core.Worktree, dir int) {
	row, t, p, ok := l.caret()
	if !ok {
		return
	}
	g, h, ok := l.geom(u, gtx, wt, row, t)
	if !ok {
		return
	}
	box := g.caretBox(l.st.Buf, p, 1).Add(image.Pt(0, g.at.Y))
	if l.goal < 0 {
		l.goal = box.Min.X + g.left()
	}
	page := max(l.size.Y-2*g.lead, g.lead)
	rows := l.pane.Md.rows
	y := box.Min.Y + dir*page
	for y < 0 && row > 0 {
		row--
		h = l.measure(u, gtx, wt, row)
		y += h
	}
	for y >= h && row < len(rows)-1 {
		y -= h
		row++
		h = l.measure(u, gtx, wt, row)
	}
	l.pane.Md.list.Position.Offset += dir * page
	l.pane.Md.list.Position.BeforeEnd = true
	from := 1
	to, next, ok := l.next(row, buffer.Pos{Line: -1}, from)
	if !ok || y < 0 {
		from = -1
		if to, next, ok = l.next(row, buffer.Pos{Line: math.MaxInt}, from); !ok {
			return
		}
	}
	if next.kind == liveClosed {
		at := l.stopIn(to, next, from)
		if dir > 0 && at.Line <= p.Line || dir < 0 && at.Line >= p.Line {
			at = p
		}
		l.into(u, gtx, wt, at)
		return
	}
	ng, _, ok := l.geom(u, gtx, wt, to, next)
	if !ok {
		return
	}
	line := 0
	switch {
	case to == row:
		line = ng.l.lineOf(y - ng.at.Y)
	case to < row:
		line = max(len(ng.l.Lines)-1, 0)
	}
	l.setCaret(ng.t.land(ng.view(l.st.Buf).pos(ng.l.near(line, l.goal-ng.left()))))
	if q := l.st.Caret(); dir > 0 && q.Less(p) || dir < 0 && p.Less(q) {
		if dir > 0 {
			l.toEnd()
		} else {
			l.setCaret(next.from)
		}
	}
}
