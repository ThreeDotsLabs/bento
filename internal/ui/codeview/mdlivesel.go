package codeview

import (
	"image"
	"slices"
	"sort"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/markdown"
)

type liveLines struct {
	from, to int
	on       bool
}

func (s liveLines) shows(t liveText) liveText {
	if s.on && t.from.Line <= s.to && t.to.Line >= s.from {
		return t.asSource()
	}
	return t
}

type liveDrag struct {
	on, moved bool
	fresh     bool
	keep      liveLines
	down, at  image.Point
	turns     int
	first     buffer.Pos
	exact     bool
	last      time.Time
	lastAt    image.Point
	clicks    int
	step      time.Time
	rest      float32
}

const (
	liveDragFrom   = unit.Dp(5)
	liveClickAgain = 400 * time.Millisecond
	liveClickNear  = unit.Dp(5)
	liveDragTurns  = 8
)

type liveHang struct{ line, room int }

func (l *mdLive) sel() buffer.Selection {
	st := l.st
	if len(st.Sels) == 0 {
		return buffer.Caret(buffer.Pos{})
	}
	return st.Sels[min(st.Primary, len(st.Sels)-1)]
}

func (l *mdLive) selected() bool { return l.placed && !l.sel().Range().Empty() }

func (st *EditorState) LiveSelection() bool { return st.liveOn() && st.live.placed }

func (l *mdLive) extendTo(p buffer.Pos) {
	l.st.Sels = []buffer.Selection{{Anchor: l.sel().Anchor, Head: l.st.Buf.ClampPos(p), Goal: -1}}
	l.st.Primary = 0
}

func (l *mdLive) pressing() bool {
	return l.drag.on && !l.drag.moved && l.sel().Range().Empty()
}

func (l *mdLive) selLines() liveLines {
	switch r := l.sel().Range(); {
	case !l.placed || l.st.Buf == nil || l.st.locked():
		return liveLines{}
	case l.pressing():
		return l.drag.keep
	case r.Empty() && !l.drag.moved:
		return liveLines{}
	default:
		return liveLines{from: r.Start.Line, to: r.End.Line, on: true}
	}
}

func (l *mdLive) extras(sel liveLines) []liveExtra {
	buf, rows := l.st.Buf, l.base
	lo, hi := sel.from+1, min(sel.to, buf.LineCount()-1)+1
	reach := func(r *MdRow) (from, to int) {
		if r.Kind == MdRowItem {
			return r.from, r.to
		}
		from, to = liveExtent(r.Block)
		return min(from, r.from), max(to, r.to)
	}
	i := max(sort.Search(len(rows), func(i int) bool { return rows[i].from > lo })-1, 0)
	for ; i > 0; i-- {
		if _, to := reach(&rows[i-1]); to < lo {
			break
		}
	}
	var out []liveExtra
	for ; i < len(rows); i++ {
		r := &rows[i]
		if from, _ := reach(r); from > hi {
			break
		}
		for _, t := range rowStops(buf, r, true) {
			if t.kind != liveClosed {
				continue
			}
			from, to := liveExtent(t.block)
			switch n := len(out); {
			case from > hi || to < lo:
			case n > 0 && from <= out[n-1].to:
				out[n-1].to = max(out[n-1].to, to)
			default:
				out = append(out, liveExtra{from: from, to: min(to, buf.LineCount())})
			}
		}
	}
	for _, line := range []int{lo, hi} {
		e := l.extraAt(line)
		if e == (liveExtra{}) || slices.ContainsFunc(out, func(o liveExtra) bool {
			return o == e || o.from <= max(e.from, e.blank) && max(e.from, e.blank) <= o.to
		}) {
			continue
		}
		out = append(out, e)
	}
	sort.SliceStable(out, func(i, j int) bool { return max(out[i].from, out[i].blank) < max(out[j].from, out[j].blank) })
	return out
}

func (l *mdLive) selectedIn(v liveView) (from, to int, past, ok bool) {
	r := l.sel().Range()
	if !v.t.shown || r.Empty() || v.t.to.Less(r.Start) || !v.t.from.Less(r.End) {
		return 0, 0, false, false
	}
	past = v.t.to.Less(r.End)
	from, to = v.offset(r.Start), v.runes()
	if !past {
		to = v.offset(r.End)
	}
	return from, to, past, from < to || past
}

func (l *mdLive) selectionRects(gtx layout.Context, st *MdStyle, g liveGeom) (boxes []image.Rectangle, end image.Rectangle) {
	from, to, past, ok := l.selectedIn(g.drawn)
	if !ok {
		return nil, end
	}
	if past {
		x, line := g.l.place(g.l.Runes)
		end = image.Rect(x, 0, x+st.Em(gtx, st.SelectEnd), g.lead)
		if line < len(g.l.Lines) {
			ln := g.l.Lines[line]
			end.Min.Y, end.Max.Y = ln.Y, ln.Y+ln.Height
		}
	}
	return g.l.Rects(from, to), end
}

func (l *mdLive) takeWord(p buffer.Pos) {
	r := l.st.Buf.WordAt(p)
	if _, t, ok := l.textAt(l.pane.Md.rows, p.Line); ok && !t.kind.written() {
		v := t.view(l.st.Buf, buffer.Pos{}, false)
		if a, b := WordAround(v.text(), v.offset(p)); a < b {
			r = v.rangeOf(a, b)
		}
	}
	l.st.Sels, l.st.Primary = []buffer.Selection{{Anchor: r.Start, Head: r.End, Goal: -1}}, 0
}

func (l *mdLive) takeText(p buffer.Pos) {
	r := buffer.Range{Start: buffer.Pos{Line: p.Line}, End: buffer.Pos{Line: p.Line, Col: l.st.Buf.LineLen(p.Line)}}
	if _, t, ok := l.textAt(l.pane.Md.rows, p.Line); ok && !t.kind.written() {
		r = buffer.Range{Start: t.asSource().from, End: t.to}
	}
	l.st.Sels, l.st.Primary = []buffer.Selection{{Anchor: r.Start, Head: r.End, Goal: -1}}, 0
}

func (v liveView) rangeOf(a, b int) (out buffer.Range) {
	at := 0
	for _, r := range v.runs {
		if a >= at && a < at+r.n {
			if out.Start = r.at.Start; !r.whole {
				out.Start = r.posIn(a - at)
			}
		}
		if b > at && b <= at+r.n {
			if out.End = r.at.End; !r.whole {
				out.End = r.posIn(b - at)
			}
		}
		at += r.n
	}
	return out
}

func (l *mdLive) endPos() buffer.Pos {
	if _, t, ok := l.next(len(l.pane.Md.rows), buffer.Pos{}, -1); ok && t.kind != liveClosed && t.kind != liveOpen {
		return t.to
	}
	return l.st.Buf.EndPos()
}

type livePlace struct {
	pos   buffer.Pos
	exact bool
	block bool
	off   int
	left  int
}

func (l *mdLive) placeIn(u *CodeView, gtx layout.Context, i int, p f32.Point) (livePlace, bool) {
	off := func(top, bottom int) int {
		switch y := int(p.Y); {
		case y < top:
			return -1
		case y >= bottom:
			return 1
		}
		return 0
	}
	at, closed := l.closedAt(u, gtx, i, p)
	if closed {
		spot := l.pane.Md.spots[i]
		return livePlace{pos: at, block: true, exact: at.Col > 0 || l.pane.Md.rows[i].Kind == MdRowCode, off: off(spot.top, spot.bottom)}, true
	}
	g, pos, ok := l.under(i, p)
	if !ok {
		return livePlace{}, false
	}
	return livePlace{pos: g.view(l.st.Buf).pos(pos.off), exact: true, off: off(g.at.Y, g.at.Y+g.l.Size.Y), left: g.left()}, true
}

func (l *mdLive) placeAt(u *CodeView, gtx layout.Context, at image.Point) (livePlace, bool) {
	v := l.pane
	pos := v.Md.list.Position
	y := min(max(at.Y, 0), max(l.size.Y-1, 0)) + pos.Offset
	for i := pos.First; i < pos.First+pos.Count && i < len(v.Md.heights); i++ {
		if y < v.Md.heights[i] {
			return l.placeIn(u, gtx, i, f32.Pt(float32(at.X-v.Md.lefts[i]), float32(y)))
		}
		y -= v.Md.heights[i]
	}
	return livePlace{pos: l.endPos()}, true
}

func (l *mdLive) gapped(at livePlace) bool {
	row, t, _, ok := l.caret()
	if !ok || at.off == 0 {
		return false
	}
	if at.off < 0 && t.to.Line >= at.pos.Line || at.off > 0 && at.pos.Line >= t.from.Line {
		return false
	}
	_, next, ok := l.next(row, t.start(), -at.off)
	return ok && next.from.Line <= at.pos.Line && at.pos.Line <= next.to.Line
}

func (l *mdLive) pressed(now time.Time, gtx layout.Context, at livePlace, shift bool) {
	d := &l.drag
	if now.Sub(d.last) < liveClickAgain && within(d.down, d.lastAt, gtx.Dp(liveClickNear)) {
		d.clicks++
	} else {
		d.clicks = 1
	}
	d.last, d.lastAt = now, d.down
	l.st.lastInput, l.goal = now, -1
	d.keep = l.selLines()
	d.on, d.moved, d.turns, d.step, d.rest = false, false, 0, time.Time{}, 0
	first := at.pos
	if d.clicks > 1 && d.exact {
		first = l.st.Buf.ClampPos(d.first)
	}
	switch {
	case d.clicks == 2:
		l.placed = true
		l.takeWord(first)
	case d.clicks > 2:
		l.placed = true
		l.takeText(first)
	case shift && l.placed:
		if !l.selected() {
			l.fromCaret()
		}
		d.on = true
		l.extendTo(at.pos)
	default:
		d.on, d.first, d.exact = true, at.pos, at.exact
		l.reveal = at.block
		l.setCaret(at.pos)
	}
}

func (l *mdLive) fromCaret() {
	if _, _, p, ok := l.caret(); ok {
		l.st.SetCaret(p)
	}
}

func within(a, b image.Point, d int) bool {
	by := a.Sub(b)
	return by.X*by.X+by.Y*by.Y <= d*d
}

func (l *mdLive) pointed(u *CodeView, gtx layout.Context) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &l.below, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel | pointer.Move})
		if !ok {
			return
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		d := &l.drag
		switch e.Kind {
		case pointer.Press:
			d.down, d.at = e.Position.Round(), e.Position.Round()
			l.belowPressed(gtx, u, e)
		case pointer.Drag:
			if at := e.Position.Round(); at != d.at {
				d.at, d.turns = at, 0
			}
		case pointer.Release:
			d.at = e.Position.Round()
			l.letGo(u, gtx)
		case pointer.Cancel, pointer.Move:
			l.dropDrag(gtx)
		}
	}
}

func (l *mdLive) holdsRows(gtx layout.Context) bool {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &l.early, Kinds: pointer.Press})
		if !ok {
			return l.drag.fresh || l.pressing()
		}
		if _, ok := ev.(pointer.Event); ok {
			l.drag.fresh = true
		}
	}
}

func (l *mdLive) letGo(u *CodeView, gtx layout.Context) {
	if l.drag.on {
		l.dragged(u, gtx)
		l.dropDrag(gtx)
	}
}

func (l *mdLive) dropDrag(gtx layout.Context) {
	d := &l.drag
	if !d.on {
		return
	}
	d.on, d.moved, d.keep = false, false, liveLines{}
	if pos := &l.pane.Md.list.Position; pos.First == 0 {
		pos.Offset = max(pos.Offset-l.slackTop, 0)
	}
	l.slackTop, l.slackBottom = 0, 0
	gtx.Execute(op.InvalidateCmd{})
}

func (l *mdLive) dragged(u *CodeView, gtx layout.Context) {
	d := &l.drag
	if !d.on || !d.moved && within(d.at, d.down, gtx.Dp(liveDragFrom)) {
		return
	}
	if l.drawnGen != l.gen || l.drawnVer != l.ver {
		gtx.Execute(op.InvalidateCmd{})
		return
	}
	at, ok := l.placeAt(u, gtx, d.at)
	if !ok || l.gapped(at) || d.moved && at.pos == l.st.Caret() || d.turns > liveDragTurns {
		return
	}
	if !l.selected() {
		l.fromCaret()
	}
	d.moved = true
	d.turns++
	l.goal = -1
	l.extendTo(at.pos)
	gtx.Execute(op.InvalidateCmd{})
}

func (l *mdLive) dragScroll(u *CodeView, gtx layout.Context) {
	d := &l.drag
	out := min(d.at.Y, 0) + max(d.at.Y-l.size.Y, 0)
	pos := &l.pane.Md.list.Position
	atEnd := out < 0 && pos.First == 0 && pos.Offset <= 0 ||
		out > 0 && pos.First+pos.Count >= len(l.pane.Md.lines) && pos.OffsetLast >= 0
	if !d.on || !d.moved || out == 0 || atEnd {
		d.step, d.rest = time.Time{}, 0
		return
	}
	dt := dragScrollFrame
	if !d.step.IsZero() {
		dt = min(gtx.Now.Sub(d.step), dragScrollMax)
	}
	st := u.mdFileStyle()
	d.step = gtx.Now
	d.rest += dragSpeed(out, EmPx(gtx, st.Body, st.Line)) * float32(dt.Seconds())
	dy := int(d.rest)
	d.rest -= float32(dy)
	d.turns = 0
	pos.Offset += dy
	pos.BeforeEnd = true
	u.WakeAt(gtx.Now.Add(dragScrollFrame))
}

func (l *mdLive) dragPin() livePin {
	s := l.sel()
	if pin := l.pinOf(s.Anchor); pin.on {
		return pin
	}
	pos, rows := l.pane.Md.list.Position, l.pane.Md.rows
	for k := range pos.Count {
		i := pos.First + k
		if s.Head.Less(s.Anchor) {
			i = pos.First + pos.Count - 1 - k
		}
		if i < len(rows) {
			if pin := l.pinOf(buffer.Pos{Line: rows[i].from - 1}); pin.on {
				return pin
			}
		}
	}
	return livePin{}
}

func (l *mdLive) makeSlack(u *CodeView, gtx layout.Context, wt core.Worktree, row, top int) {
	st, rows := u.mdFileStyle(), l.pane.Md.rows
	low := max(EmPx(gtx, st.Body, st.Line)/2, 1)
	if row*low < top {
		y := top
		for i := row - 1; i >= 0 && y > 0; i-- {
			y -= l.measure(u, gtx, wt, i)
		}
		l.slackTop = max(y, 0)
	}
	if y := top; (len(rows)-row)*low < l.size.Y-top {
		for i := row; i < len(rows) && y < l.size.Y; i++ {
			y += l.measure(u, gtx, wt, i)
		}
		l.slackBottom = max(l.size.Y-y, 0)
	}
}

func (l *mdLive) markerShows(it *markdown.Item) bool {
	sel := l.selLines()
	if !sel.on || len(it.Marks) == 0 || len(it.Blocks) == 0 || it.Blocks[0].Kind == markdown.List {
		return false
	}
	line := it.Marks[0].Range.Start.Line
	return sel.from <= line && line <= sel.to
}

func (u *CodeView) liveMarker(gtx layout.Context, id string, st *MdStyle, r MdRow, run MdSetting) int {
	column := st.Em(gtx, st.MarkerWidth)
	l := u.liveRow()
	it := &r.Block.Items[r.index]
	if l == nil || !l.markerShows(it) {
		return max(u.mdMarker(gtx, id, st, r, run), column)
	}
	m := op.Record(gtx.Ops)
	column = max(u.mdMarker(gtx, id, st, r, run), column)
	m.Stop()
	l.hang = liveHang{line: it.Marks[0].Range.Start.Line, room: column + r.Depth*st.Em(gtx, st.MarkerWidth)}
	return column
}
