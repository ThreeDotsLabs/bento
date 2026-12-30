package codeview

import (
	"image"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/markdown"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type mdLive struct {
	st   *EditorState
	pane *DiffPane

	doc                   markdown.Doc
	lines                 []string
	ver                   uint64
	whole                 uint64
	read                  bool
	due                   time.Time
	dueFor                uint64
	reading               bool
	result                chan liveRead
	base                  []MdRow
	stale                 bool
	shown                 liveExtra
	many                  []liveExtra
	shownFor              liveShownFor
	gen                   int
	dirty                 bool
	cols                  int
	drag                  liveDrag
	extend                bool
	hang                  liveHang
	slackTop, slackBottom int
	pin                   livePin
	drawnGen              int
	drawnVer              uint64
	half                  int

	reads int
	found liveCaretAt
	trail liveTrail

	placed         bool
	goal           int
	reveal, centre bool
	top            bool
	kept           docTop
	look           liveLook
	jumped         bool
	readTop        docTop
	geoms          map[int]liveGeom
	boxes          map[int][]liveBox
	controls       map[int][]image.Rectangle
	folds          map[int]*uiview.MdFold
	wides          map[int]*liveWide
	link           liveLink
	held           bool
	overLine       int
	overAt         f32.Point
	size           image.Point
	measuring      bool
	scratch        op.Ops
	below, early   int
}

type liveRead struct {
	ver  uint64
	doc  markdown.Doc
	rows []MdRow
}

func readLive(lines []string, ver uint64) liveRead {
	r := liveRead{ver: ver, doc: markdown.ParseDoc(strings.Join(lines, "\n"))}
	r.rows = liveRows(&r.doc, 0, len(r.doc.Parts), lines)
	if len(r.doc.Parts) == 0 {
		r.rows = slices.Insert(r.rows, 0, blankRow(1, lines[0], 0))
	}
	return r
}

func fillEmptyItems(doc []markdown.Block) {
	for i := range doc {
		b := &doc[i]
		fillEmptyItems(b.Children)
		for j := range b.Items {
			it := &b.Items[j]
			if n := len(it.Marks); len(it.Blocks) == 0 && n > 0 {
				p := it.Marks[n-1].Range.End
				it.Blocks = []markdown.Block{liveBlock(markBlank, buffer.Range{Start: p, End: p})}
				continue
			}
			fillEmptyItems(it.Blocks)
		}
	}
}

func blockRow(b markdown.Block, depth int) MdRow {
	return MdRow{Kind: MdRowBlock, Block: b, Depth: depth, from: b.From, to: b.To}
}

func blankRow(line int, text string, depth int) MdRow {
	at := buffer.Pos{Line: line - 1, Col: utf8.RuneCountInString(text)}
	return blockRow(liveBlock(markBlank, buffer.Range{Start: at, End: at}), depth)
}

func (r *MdRow) isBlank() bool {
	kind, ok := liveMark(r.Block)
	return ok && kind == markBlank && r.Kind == MdRowBlock
}

func blankDepth(text string, depth int) int {
	return min(depth, len(strings.ReplaceAll(text, "\t", "    "))/2)
}

func (r *MdRow) textDepth() int {
	if r.Kind == MdRowItem {
		return r.Depth + 1
	}
	return r.Depth
}

func appendWritten(rows []MdRow, kind markdown.MarkKind, from, to, depth int, lineLen func(int) int) []MdRow {
	for l := from - 1; l < to; l++ {
		rows = append(rows, blockRow(liveBlock(kind, buffer.Range{Start: buffer.Pos{Line: l}, End: buffer.Pos{Line: l, Col: lineLen(l)}}), depth))
	}
	return rows
}

func writtenOn(prev, cur MdRow) bool {
	written := func(b markdown.Block) bool {
		kind, ok := liveMark(b)
		return ok && (kind == markInner || kind == markSource)
	}
	return cur.from == prev.to+1 && written(cur.Block) && written(prev.Block)
}

func (v *EditorPane) liveOf(u *CodeView, st *EditorState, wt core.Worktree) *mdLive {
	d, l := v.docView(u, st, wt), st.liveState()
	d.doc.split = false
	if d.doc.live == nil {
		top := d.topLine()
		d.doc.live, l.pane, l.stale = l, d, true
		l.drawnGen = -1
		d.Md.scrollPair = -1
		d.Md.TextSel = mdTextSel{}
		l.drag = liveDrag{}
		l.sync()
		d.setTopLine(top)
		return l
	}
	l.sync()
	return l
}

func (st *EditorState) liveState() *mdLive {
	if st.live == nil {
		st.live = &mdLive{st: st, goal: -1, geoms: map[int]liveGeom{}, folds: map[int]*uiview.MdFold{}, overLine: -1, drawnGen: -1}
	}
	return st.live
}

func (st *EditorState) arriveLive(before string) {
	l := st.liveState()
	l.goal = -1
	scrolled := before == core.MDRendered && l.readTop.line > 0 && l.pane != nil && l.pane.topLine() != l.readTop
	l.reveal = l.placed && (l.jumped || !scrolled)
	l.centre = l.placed && (l.jumped || before == core.MDSource || before == core.MDSplit)
	l.jumped = false
}

func (st *EditorState) leftLive(before, view string) {
	if !mdOn(st) || view == before {
		return
	}
	l := st.liveState()
	switch view {
	case core.MDRendered:
		l.readTop = docTop{}
	default:
		if before == core.MDLive && l.placed {
			st.PendingReveal = true
		}
		l.placed = true
	}
}

func (st *EditorState) seenRendered() {
	if l := st.live; l != nil && l.readTop.line == 0 {
		l.readTop = st.Doc.topLine()
	}
}

func (l *mdLive) firstCaret(u *CodeView, gtx layout.Context, wt core.Worktree) {
	if l.placed || !l.st.liveOn() || l.size.X == 0 {
		return
	}
	if p, ok := l.firstInView(u, gtx, wt); ok {
		l.setCaret(p)
	} else {
		l.toEnd()
	}
}

func (l *mdLive) firstInView(u *CodeView, gtx layout.Context, wt core.Worktree) (p buffer.Pos, ok bool) {
	buf, rows := l.st.Buf, l.pane.Md.rows
	pos := l.pane.Md.list.Position
	row, y := min(pos.First, len(rows)), -pos.Offset
	for y > 0 && row > 0 {
		row--
		y -= l.measure(u, gtx, wt, row)
	}
	var cut, other buffer.Pos
	cutOK, otherOK, otherWhole := false, false, false
	for ; row < len(rows) && y < l.size.Y; row++ {
		h := l.measure(u, gtx, wt, row)
		for _, t := range rowStops(buf, &rows[row], true) {
			if t.kind == liveClosed || rows[row].isBlank() {
				if !otherWhole && y+h > 0 {
					other = l.stopIn(row, t, 1)
					if t.kind == liveBlank {
						other.Col = 0
					}
					otherOK, otherWhole = true, y >= 0
				}
				continue
			}
			g, laid := l.geoms[t.from.Line]
			if !laid {
				continue
			}
			top := y + g.at.Y
			if top >= 0 && top < l.size.Y {
				return t.view(buf, buffer.Pos{}, false).pos(0), true
			}
			for _, ln := range g.l.Lines {
				if at := top + ln.Y; !cutOK && len(ln.Frags) > 0 && at >= 0 && at < l.size.Y {
					cut, cutOK = g.view(buf).pos(ln.Frags[0].RuneAt), true
				}
			}
		}
		y += h
	}
	if cutOK {
		return cut, true
	}
	return other, otherOK
}

func (st *EditorState) LiveSettledForTest() bool {
	l := st.live
	return l != nil && l.read && l.whole == st.Buf.Version() && !l.reading
}

func (l *mdLive) jump(far bool) {
	l.placed, l.goal = true, -1
	l.jumped = l.st.shownMD != core.MDLive
	l.reveal, l.centre, l.top = true, far, false
}

func (st *EditorState) GoTo(p buffer.Pos) {
	st.SetCaret(p)
	st.PendingReveal, st.PendingCentre = true, true
	if st.liveOn() {
		st.live.jump(true)
	}
}

func (l *mdLive) toHeading(line int) {
	l.sync()
	p := buffer.Pos{Line: line}
	if _, t, ok := l.textAt(l.pane.Md.rows, line); ok && t.kind == liveHead {
		p = t.view(l.st.Buf, buffer.Pos{}, false).pos(0)
	}
	l.st.SetCaret(p)
	l.jump(false)
	l.top = true
}

func (st *EditorState) keepLiveTop(edits []buffer.Edit) {
	l := st.live
	if l == nil || st.Doc == nil || st.Doc.doc.live != l {
		return
	}
	if l.kept.line == 0 {
		l.kept = l.pane.topLine()
	}
	if l.kept.line > 0 {
		l.kept.line = buffer.MapPos(buffer.Pos{Line: l.kept.line - 1}, edits, buffer.Right).Line + 1
	}
}

type liveLook struct {
	style   *MdStyle
	measure float32
	width   int
}

func (l *mdLive) relook(u *CodeView) {
	now := liveLook{u.mdFileStyle(), u.mdMeasure(), l.size.X}
	if l.look != now {
		l.look = now
		l.hold()
	}
}

func (st *EditorState) liveOn() bool {
	return st.Rendered && st.Live && !st.locked() && st.live != nil && st.live.pane != nil
}

func (st *EditorState) leaveLive() {
	d := st.Doc
	if d == nil || d.doc.live == nil {
		return
	}
	top := d.topLine()
	d.doc.live = nil
	d.Text, d.Diff, d.Md.key = st.Buf.Lines(), gitdiff.FileDiff{}, ""
	st.docVer = st.Buf.Version()
	d.buildRendered(st.Path)
	d.layMDLines(nil)
	d.setTopLine(top)
}

type docTop struct{ line, offset int }

func (v *DiffPane) topLine() docTop {
	pos := v.Md.list.Position
	from, _ := v.docLineFrom(pos.First)
	return docTop{line: from, offset: pos.Offset}
}

func (v *DiffPane) setTopLine(t docTop) {
	if t.line == 0 {
		return
	}
	i := sort.Search(len(v.Md.rows), func(i int) bool { return v.Md.rows[i].from >= t.line })
	if i == len(v.Md.rows) {
		return
	}
	if at := v.Md.list.Position.First; at < len(v.Md.rows) && v.Md.rows[at].from == t.line {
		i = at
	}
	if v.Md.rows[i].from != t.line {
		t.offset = 0
	}
	v.Md.list.Position.First, v.Md.list.Position.Offset = i, t.offset
	v.Md.list.Position.BeforeEnd = true
}

func (l *mdLive) sync() {
	if buf := l.st.Buf; !l.read {
		l.lines = buf.Lines()
		l.take(readLive(l.lines, buf.Version()))
	} else if l.ver != buf.Version() {
		l.follow()
	}
	l.show()
	l.kept = docTop{}
}

func (l *mdLive) withBlank(rows []MdRow, line int) []MdRow {
	at := buffer.Pos{Line: line - 1, Col: l.st.Buf.LineLen(line - 1)}
	b := liveBlock(markBlank, buffer.Range{Start: at, End: at})
	i := sort.Search(len(rows), func(i int) bool { return rows[i].from > line })
	marks := strings.Count(l.st.Buf.Line(line-1), ">")
	if marks > 0 && i > 0 {
		r := rows[i-1]
		switch {
		case r.Kind == MdRowBlock && r.Block.Kind == markdown.Quote:
			r.Block = quoteWith(r.Block, b, marks)
		case r.Kind == MdRowItem && len(r.own) == 1 && r.own[0].Kind == markdown.Quote:
			r.own = []markdown.Block{quoteWith(r.own[0], b, marks)}
		default:
			marks = 0
		}
		if marks > 0 {
			r.to = max(r.to, line)
			out := slices.Clone(rows)
			out[i-1] = r
			return out
		}
	}
	depth := 0
	if i > 0 {
		depth = blankDepth(l.st.Buf.Line(line-1), rows[i-1].textDepth())
	}
	return slices.Insert(slices.Clone(rows), i, blockRow(b, depth))
}

func quoteWith(q, b markdown.Block, marks int) markdown.Block {
	i := sort.Search(len(q.Children), func(i int) bool { return q.Children[i].From > b.From })
	q.Children = slices.Clone(q.Children)
	if marks > 1 && i > 0 && q.Children[i-1].Kind == markdown.Quote {
		q.Children[i-1] = quoteWith(q.Children[i-1], b, marks-1)
	} else {
		q.Children = slices.Insert(q.Children, i, b)
	}
	q.To = max(q.To, b.To)
	return q
}

func (l *mdLive) textAt(rows []MdRow, line int) (int, liveText, bool) {
	in := func(i int) (liveText, bool) {
		if r := &rows[i]; r.from <= line+1 && line+1 <= r.to {
			for _, t := range rowTexts(l.st.Buf, r) {
				if t.from.Line <= line && line <= t.to.Line {
					return t, true
				}
			}
		}
		return liveText{}, false
	}
	near := sort.Search(len(rows), func(i int) bool { return rows[i].from > line+1 }) - 1
	if near >= 0 {
		if t, ok := in(near); ok {
			return near, t, true
		}
	}
	for i := range rows {
		if t, ok := in(i); ok {
			return i, t, true
		}
	}
	return 0, liveText{}, false
}

func (l *mdLive) caret() (row int, t liveText, p buffer.Pos, ok bool) {
	if !l.placed || l.st.Buf == nil {
		return 0, t, p, false
	}
	key := caretKey{at: l.st.Caret(), ver: l.ver, gen: l.gen, reads: l.reads, sel: l.selLines()}
	if c := &l.found; c.key != key || !c.set {
		c.key, c.set = key, true
		c.row, c.t, c.ok = l.textAt(l.pane.Md.rows, key.at.Line)
		c.t = key.sel.shows(c.t)
		if l.trail.at != key.at || l.trail.ver != l.ver {
			l.trail = liveTrail{}
		}
		c.t.trail = l.trail.spans
		if c.p = key.at; c.ok {
			c.p = c.t.snap(l.st.Buf, key.at)
		}
	}
	c := &l.found
	return c.row, c.t, c.p, c.ok
}

type caretKey struct {
	at         buffer.Pos
	ver        uint64
	gen, reads int
	sel        liveLines
}

type liveCaretAt struct {
	key caretKey
	set bool
	row int
	t   liveText
	p   buffer.Pos
	ok  bool
}

func (l *mdLive) setCaret(p buffer.Pos) {
	if l.extend && l.placed {
		l.extendTo(p)
		return
	}
	l.st.SetCaret(p)
	l.placed, l.trail, l.found.set = true, liveTrail{}, false
}

type liveTrail struct {
	at    buffer.Pos
	ver   uint64
	spans []buffer.Range
}
