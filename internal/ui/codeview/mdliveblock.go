package codeview

import (
	"fmt"
	"image"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/markdown"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type liveExtra struct {
	blank    int
	from, to int
}

type liveShownFor struct {
	line, reads  int
	ver          uint64
	placed, held bool
	sel          liveLines
}

type livePin struct {
	at buffer.Pos
	y  int
	on bool
}

type liveBox struct {
	at    image.Rectangle
	block markdown.Block
}

func liveMark(b markdown.Block) (markdown.MarkKind, bool) {
	if b.Src == nil || len(b.Src.Marks) == 0 || b.Src.Marks[0].Kind >= 0 {
		return 0, false
	}
	return b.Src.Marks[0].Kind, true
}

func (r *MdRow) isOpen() bool {
	kind, ok := liveMark(r.Block)
	return ok && kind == markOpen
}

func liveExtent(b markdown.Block) (from, to int) {
	if b.HTMLFrom > 0 {
		return int(b.HTMLFrom), int(b.HTMLTo)
	}
	return b.From, b.To
}

func holdsBlocks(b markdown.Block) bool {
	return (b.Kind == markdown.Quote || b.Kind == markdown.List) && b.HTMLFrom == 0
}

func closedText(buf *buffer.Buffer, b markdown.Block, marker *markdown.Item) liveText {
	from, to := liveExtent(b)
	from = max(1, min(from, buf.LineCount()))
	last := max(from, min(to, buf.LineCount())) - 1
	return liveText{kind: liveClosed, block: b, from: afterMarker(from, marker), to: buffer.Pos{Line: last, Col: buf.LineLen(last)}}
}

func afterMarker(line int, item *markdown.Item) buffer.Pos {
	if item != nil && len(item.Marks) > 0 {
		if at := item.Marks[len(item.Marks)-1].Range.End; at.Line == line-1 {
			return at
		}
	}
	return buffer.Pos{Line: line - 1}
}

func rowTexts(buf *buffer.Buffer, r *MdRow) []liveText { return rowStops(buf, r, false) }

func rowStops(buf *buffer.Buffer, r *MdRow, closed bool) []liveText {
	var out []liveText
	var add func(bs []markdown.Block, marker, item *markdown.Item, quote []buffer.Range)
	add = func(bs []markdown.Block, marker, item *markdown.Item, quote []buffer.Range) {
		for i, b := range bs {
			if i > 0 {
				marker, item, quote = nil, nil, nil
			}
			switch {
			case holdsBlocks(b) && b.Kind == markdown.Quote:
				var marks []buffer.Range
				if b.Src != nil {
					for _, m := range b.Src.Marks {
						marks = append(marks, m.Range)
					}
				}
				add(b.Children, marker, nil, marks)
			case holdsBlocks(b):
				for j := range b.Items {
					add(b.Items[j].Blocks, &b.Items[j], &b.Items[j], nil)
				}
			default:
				if t, ok := liveTextOf(buf, b); ok {
					t.item, t.quote = item, quote
					out = append(out, t)
				} else if closed {
					out = append(out, closedText(buf, b, marker))
				}
			}
		}
	}
	switch {
	case r.isOpen():
		if t, ok := liveTextOf(buf, r.Block); ok {
			out = append(out, t)
		}
	case r.Kind == MdRowTable || r.Kind == MdRowCode || r.Block.HTMLFrom > 0:
		if closed {
			out = append(out, closedText(buf, r.Block, nil))
		}
	case r.Kind == MdRowItem:
		add(r.own, &r.Block.Items[r.index], &r.Block.Items[r.index], nil)
	case r.Block.Kind != markdown.List:
		add([]markdown.Block{r.Block}, nil, nil, nil)
	}
	return out
}

func (l *mdLive) next(row int, from buffer.Pos, dir int) (at int, t liveText, ok bool) {
	rows := l.pane.Md.rows
	for i := max(row, 0); i < len(rows)+1 && i >= 0; i += dir {
		if i == len(rows) {
			if dir > 0 {
				break
			}
			continue
		}
		stops := rowStops(l.st.Buf, &rows[i], true)
		for k := range stops {
			t := stops[k]
			if dir < 0 {
				t = stops[len(stops)-1-k]
			}
			if i == row && !(dir > 0 && from.Less(t.from) || dir < 0 && t.from.Less(from)) {
				continue
			}
			return i, t, true
		}
	}
	return 0, t, false
}

func coverOf(rows []MdRow, line int) (markdown.Block, bool) {
	over := func(b markdown.Block) bool {
		from, to := liveExtent(b)
		return from <= line && line <= to
	}
	var in func(bs []markdown.Block) (markdown.Block, bool)
	in = func(bs []markdown.Block) (markdown.Block, bool) {
		for _, b := range bs {
			switch {
			case !over(b):
			case !holdsBlocks(b):
				return b, true
			case b.Kind == markdown.Quote:
				return in(b.Children)
			default:
				for _, it := range b.Items {
					if c, ok := in(it.Blocks); ok {
						return c, true
					}
				}
				return b, false
			}
		}
		return markdown.Block{}, false
	}
	at := func(i int) (markdown.Block, bool) {
		if i < 0 || i >= len(rows) {
			return markdown.Block{}, false
		}
		r := &rows[i]
		switch {
		case r.Kind == MdRowItem && r.Block.HTMLFrom == 0:
			return in(r.own)
		case over(r.Block):
			return in([]markdown.Block{r.Block})
		}
		return markdown.Block{}, false
	}
	near := sort.Search(len(rows), func(i int) bool { return rows[i].from > line }) - 1
	for _, i := range [2]int{near, near + 1} {
		if b, ok := at(i); ok {
			return b, true
		}
	}
	for i := range rows {
		if b, ok := at(i); ok {
			return b, true
		}
	}
	return markdown.Block{}, false
}

func (l *mdLive) extra() liveExtra {
	if !l.placed || l.st.locked() {
		return liveExtra{}
	}
	return l.extraAt(min(l.st.Caret().Line, l.st.Buf.LineCount()-1) + 1)
}

func (l *mdLive) extraAt(line int) liveExtra {
	buf := l.st.Buf
	if _, t, ok := l.textAt(l.base, line-1); ok {
		if from, ok := l.goesOn(line); ok && t.kind == liveBlank {
			return liveExtra{from: from, to: line}
		}
		return liveExtra{}
	}
	if b, ok := coverOf(l.base, line); ok {
		from, to := liveExtent(b)
		return liveExtra{from: from, to: min(to, buf.LineCount())}
	}
	if from, ok := l.goesOn(line); ok {
		return liveExtra{from: from, to: line}
	}
	if strings.Trim(buf.Line(line-1), "> \t") == "" {
		return liveExtra{blank: line}
	}
	return liveExtra{from: line, to: line}
}

func (l *mdLive) goesOn(line int) (from int, ok bool) {
	if line <= l.shown.from || line > l.shown.to || strings.Trim(l.st.Buf.Line(line-1), "> \t") != "" {
		return 0, false
	}
	b, ok := coverOf(l.base, line-1)
	if !ok || b.From != l.shown.from || b.HTMLFrom > 0 {
		return 0, false
	}
	return b.From, b.Kind == markdown.Table || b.Kind == markdown.Code && !l.fenceClosed(b)
}

func (l *mdLive) fenceClosed(b markdown.Block) bool {
	fence := func(line int) string {
		text := strings.TrimLeft(l.st.Buf.Line(line-1), "> \t")
		if len(text) > 3 {
			text = text[:3]
		}
		return text
	}
	return b.Front || b.From < b.To && (fence(b.To) == "```" || fence(b.To) == "~~~") && fence(b.From) == fence(b.To)
}

func (l *mdLive) show() {
	held := l.pressing()
	sel := l.selLines()
	from := liveShownFor{line: l.st.Caret().Line, reads: l.reads, ver: l.ver, placed: l.placed && !l.st.locked(), held: held, sel: sel}
	if !l.stale && (held || from == l.shownFor) {
		return
	}
	extra, many := liveExtra{}, []liveExtra(nil)
	work := func() {
		if sel.on {
			many = l.extras(sel)
		} else {
			extra = l.extra()
		}
	}
	work()
	if l.dirty && extra != l.shown {
		l.clean()
		work()
	}
	from.reads = l.reads
	if sel != l.shownFor.sel {
		l.hold()
	}
	l.shownFor = from
	if !l.stale && extra == l.shown && slices.Equal(many, l.many) {
		return
	}
	v := l.pane
	l.hold()
	top := v.topLine()
	if l.kept.line > 0 {
		top = l.kept
	}
	was := v.Md.rows
	if extra.to > 0 && (l.shown.to == 0 || extra.from != l.shown.from) {
		l.cols = l.widest(extra)
	}
	l.stale, l.shown, l.many = false, extra, many
	l.dropWides()
	rows := l.base
	switch {
	case len(many) > 0:
		rows = l.withMany(rows, many)
	case extra.blank > 0:
		rows = l.withBlank(rows, extra.blank)
	case extra.to > 0:
		rows = l.withOpen(rows, extra)
	}
	v.Md.rows, v.Md.old = rows, rows
	if len(v.Md.pairs) != len(rows) {
		v.Md.pairs = make([]MdPair, len(rows))
	}
	for i := range rows {
		v.Md.pairs[i] = MdPair{Kind: MdSame, Old: i, New: i}
	}
	l.gen++
	v.Md.key, v.Md.linesKey = fmt.Sprintf("live:%d", l.gen), ""
	v.Md.codes = nil
	v.Md.tables = movedTables(v.Md.tables, was, rows)
	v.outline.stale = true
	v.layMDLines(nil)
	clear(l.geoms)
	clear(l.boxes)
	clear(l.controls)
	v.setTopLine(top)
}

func (l *mdLive) asBase() bool { return l.shown == (liveExtra{}) && len(l.many) == 0 }

func movedTables(tables map[mdBlockKey]*MdTableLaid, was, now []MdRow) map[mdBlockKey]*MdTableLaid {
	if len(tables) == 0 {
		return tables
	}
	at := map[*markdown.BlockSource]int{}
	for i := range now {
		if r := &now[i]; r.Kind == MdRowTable && r.First && r.Block.Src != nil {
			at[r.Block.Src] = i
		}
	}
	out := make(map[mdBlockKey]*MdTableLaid, len(tables))
	for key, t := range tables {
		if key.row < len(was) {
			if i, ok := at[was[key.row].Block.Src]; ok {
				out[mdBlockKey{key.side, i}] = t
			}
		}
	}
	return out
}

func (l *mdLive) withOpen(rows []MdRow, extra liveExtra) []MdRow {
	out, i := l.openInto(make([]MdRow, 0, len(rows)+extra.to-extra.from+1), rows, 0, extra, l.cols)
	return append(out, rows[i:]...)
}

func (l *mdLive) withMany(rows []MdRow, many []liveExtra) []MdRow {
	n := len(rows)
	for _, e := range many {
		n += max(e.to-e.from, 0) + 1
	}
	out, i := make([]MdRow, 0, n), 0
	for _, e := range many {
		if e.blank == 0 {
			out, i = l.openInto(out, rows, i, e, l.widest(e))
		}
	}
	out = append(out, rows[i:]...)
	for _, e := range many {
		if e.blank > 0 {
			out = l.withBlank(out, e.blank)
		}
	}
	return out
}

func (l *mdLive) widest(extra liveExtra) int {
	cols := 0
	for i := extra.from; i <= extra.to; i++ {
		cols = max(cols, utf8.RuneCountInString(mdExpandTabs(l.st.Buf.Line(i-1))))
	}
	return cols
}

func (l *mdLive) openInto(out, rows []MdRow, i int, extra liveExtra, cols int) ([]MdRow, int) {
	buf := l.st.Buf
	over := func(b markdown.Block) bool {
		from, to := liveExtent(b)
		return from <= extra.to && to >= extra.from
	}
	done := false
	var put func(bs []markdown.Block, marker *markdown.Item) []markdown.Block
	put = func(bs []markdown.Block, marker *markdown.Item) []markdown.Block {
		out := make([]markdown.Block, 0, len(bs))
		for i, b := range bs {
			if i > 0 {
				marker = nil
			}
			switch {
			case !over(b):
			case holdsBlocks(b) && b.Kind == markdown.Quote:
				b.Children = put(b.Children, marker)
				b.To = max(b.To, extra.to)
			case holdsBlocks(b):
				b.Items = slices.Clone(b.Items)
				for i := range b.Items {
					b.Items[i].Blocks = put(b.Items[i].Blocks, &b.Items[i])
				}
			case done:
				continue
			default:
				done = true
				b = liveBlock(markOpen, buffer.Range{Start: afterMarker(extra.from, marker), End: buffer.Pos{Line: extra.to - 1, Col: buf.LineLen(extra.to - 1)}})
			}
			out = append(out, b)
		}
		return out
	}
	from := i + sort.Search(len(rows)-i, func(n int) bool { return rows[i+n].from >= extra.from })
	out = append(out, rows[i:from]...)
	for i = from; i < len(rows) && rows[i].from <= extra.to; i++ {
	}
	held := rows[from:i]
	if n := len(out); n > 0 {
		held = append([]MdRow{out[n-1]}, held...)
		out = out[:n-1]
	}
	for _, r := range held {
		switch {
		case r.Kind == MdRowItem && r.Block.HTMLFrom == 0:
			if len(r.own) > 0 && over(r.own[0]) {
				if r.own = put(r.own, &r.Block.Items[r.index]); done {
					r.to = max(r.to, extra.to)
				}
			}
		case !over(r.Block):
		case holdsBlocks(r.Block):
			r.Block.Children = put(r.Block.Children, nil)
			r.to = max(r.to, extra.to)
		default:
			if !done {
				out, done = l.appendOpen(out, extra, r.Depth, cols), true
			}
			continue
		}
		out = append(out, r)
	}
	if !done {
		out = l.appendOpen(out, extra, 0, cols)
	}
	return out, i
}

func (l *mdLive) appendOpen(rows []MdRow, extra liveExtra, depth, cols int) []MdRow {
	for n := extra.from; n <= extra.to; n++ {
		text := l.st.Buf.Line(n - 1)
		b := liveBlock(markOpen, buffer.Range{Start: buffer.Pos{Line: n - 1}, End: buffer.Pos{Line: n - 1, Col: utf8.RuneCountInString(text)}})
		rows = append(rows, MdRow{Kind: MdRowCode, Block: b, index: n - extra.from, line: text, hasLine: true, Depth: depth, First: n == extra.from, last: n == extra.to, from: n, to: n, cols: int32(cols)})
	}
	return rows
}

func (l *mdLive) clean() {
	if !l.dirty {
		return
	}
	l.dirty = false
	l.reread(l.shown.from-1, min(l.shown.to, len(l.lines)), 0)
}

func (l *mdLive) stretch(a, b, by int) bool {
	s := l.shown
	if s.to == 0 || a < s.from || b >= s.to {
		return false
	}
	parts := l.doc.Parts
	p := sort.Search(len(parts), func(i int) bool { return parts[i].To >= s.from })
	if p == len(parts) || parts[p].From != s.from || b >= parts[p].To || parts[p].End != parts[p].First+1 || holdsBlocks(l.doc.Blocks[parts[p].First]) {
		return false
	}
	l.dirty = true
	if by == 0 {
		for i := a; i < b; i++ {
			if r := sort.Search(len(l.pane.Md.rows), func(r int) bool { return l.pane.Md.rows[r].from > i }); r < len(l.pane.Md.rows) && l.pane.Md.rows[r].isOpen() {
				l.pane.Md.rows[r].line = l.lines[i]
			}
		}
		return true
	}
	from, to := parts[p].From, parts[p].To
	l.doc.Stretch(p, by)
	l.putRows(from, to, by, []MdRow{blockRow(l.doc.Blocks[parts[p].First], 0)})
	return true
}

func fillGaps(bs []markdown.Block, from, to int, lines []string, kind markdown.MarkKind, start func(line int) (col int, ok bool)) []markdown.Block {
	var out []markdown.Block
	at := from
	gap := func(i, last int) {
		for ; at <= last; at++ {
			if at < 1 || at > len(lines) {
				continue
			}
			col, ok := start(at)
			if text := []rune(lines[at-1]); !ok || col >= len(text) || strings.TrimSpace(string(text[col:])) == "" {
				continue
			}
			if out == nil {
				out = slices.Clone(bs[:i])
			}
			out = append(out, liveBlock(kind, buffer.Range{Start: buffer.Pos{Line: at - 1, Col: col}, End: buffer.Pos{Line: at - 1, Col: utf8.RuneCountInString(lines[at-1])}}))
		}
	}
	for i := range bs {
		b := &bs[i]
		first, last := liveExtent(*b)
		gap(i, first-1)
		if holdsBlocks(*b) {
			end := to
			if i+1 < len(bs) {
				next, _ := liveExtent(bs[i+1])
				end = max(next-1, last)
			}
			fillBlock(b, end, lines)
			last = max(last, b.To)
		}
		if out != nil {
			out = append(out, *b)
		}
		at = max(at, last+1)
	}
	gap(len(bs), to)
	if out == nil {
		return bs
	}
	return out
}

func fillBlock(b *markdown.Block, to int, lines []string) {
	inner := func(line int) (col int, rest string) {
		text := lines[line-1]
		n := len(mdQuoteRE.FindString(text))
		rest = strings.TrimLeft(text[n:], " \t")
		return utf8.RuneCountInString(text) - utf8.RuneCountInString(rest), rest
	}
	grow := func(bs []markdown.Block, last int) int {
		if n := len(bs); n > 0 {
			_, t := liveExtent(bs[n-1])
			return max(last, t)
		}
		return last
	}
	if b.Kind == markdown.Quote {
		b.Children = fillGaps(b.Children, b.From, to, lines, markInner, func(line int) (int, bool) {
			col, _ := inner(line)
			return col, mdQuoteRE.MatchString(lines[line-1])
		})
		b.To = grow(b.Children, b.To)
		return
	}
	for i := range b.Items {
		it, end := &b.Items[i], to
		if i+1 < len(b.Items) {
			end = max(b.Items[i+1].From-1, it.From)
		}
		it.Blocks = fillGaps(it.Blocks, it.From, end, lines, markInner, func(line int) (int, bool) {
			if line == it.From {
				if n := len(it.Marks); n > 0 && it.Marks[n-1].Range.End.Line == line-1 {
					return it.Marks[n-1].Range.End.Col, true
				}
				return 0, false
			}
			col, _ := inner(line)
			text := lines[line-1]
			return col, strings.TrimLeft(text[len(mdQuoteRE.FindString(text)):], " \t") != text[len(mdQuoteRE.FindString(text)):]
		})
		it.To = grow(it.Blocks, it.To)
		b.To = max(b.To, it.To)
	}
}

func liveRows(doc *markdown.Doc, i, j int, lines []string) []MdRow {
	var rows []MdRow
	first, last := partsReach(doc, i, j, lines)
	blanks := func(k, from, to int) {
		for line := from + 1; line <= to; line++ {
			if text := lines[line-1]; strings.TrimSpace(text) == "" {
				depth := 0
				if text != "" {
					depth = blankDepth(text, depthAfter(doc, k-1))
				}
				rows = append(rows, blankRow(line, text, depth))
			}
		}
	}
	for k := i; k < j; k++ {
		p := doc.Parts[k]
		blanks(k, first, p.From-1)
		first = p.To + 1
		bs := fillGaps(doc.Blocks[p.First:p.End], p.From, p.To, lines, markSource, func(int) (int, bool) { return 0, true })
		fillEmptyItems(bs)
		rows = append(rows, MdRowsOf(bs)...)
	}
	blanks(j, first, last)
	return rows
}

func partsReach(doc *markdown.Doc, i, j int, lines []string) (from, to int) {
	from, to = 1, len(lines)
	if i > 0 {
		from = doc.Parts[i-1].To + 1
	}
	if j < len(doc.Parts) {
		to = doc.Parts[j].From - 1
	}
	return from, to
}

func depthAfter(doc *markdown.Doc, k int) int {
	if k < 0 || doc.Parts[k].End == doc.Parts[k].First {
		return 0
	}
	list := doc.Blocks[doc.Parts[k].End-1]
	if list.Kind != markdown.List || !holdsBlocks(list) || len(list.Items) == 0 {
		return 0
	}
	list.Items = list.Items[len(list.Items)-1:]
	rows := MdRowsOf([]markdown.Block{list})
	return rows[len(rows)-1].textDepth()
}

func (l *mdLive) hold() {
	l.pin = livePin{}
	if l.drawnGen != l.gen || l.drawnVer != l.ver || !l.placed {
		return
	}
	if l.drag.moved {
		l.pin = l.dragPin()
		return
	}
	l.pin = l.pinOf(l.st.Caret())
}

func (l *mdLive) pinOf(p buffer.Pos) livePin {
	y, ok := l.lineY(p)
	return livePin{at: p, y: y, on: ok}
}

func (l *mdLive) lineY(p buffer.Pos) (int, bool) {
	line := p.Line + 1
	if row, t, ok := l.textAt(l.pane.Md.rows, p.Line); ok {
		if box, ok := l.placeOn(row, t, p); ok {
			return (box.Min.Y + box.Max.Y) / 2, true
		}
	}
	v := l.pane
	rows, pos := v.Md.rows, v.Md.list.Position
	top := func(i int) (int, bool) {
		if i < pos.First || i > pos.First+pos.Count || i >= len(rows) || i >= len(v.Md.heights) {
			return 0, false
		}
		y := -pos.Offset
		for k := pos.First; k < i; k++ {
			if v.Md.heights[k] == 0 {
				return 0, false
			}
			y += v.Md.heights[k]
		}
		return y, true
	}
	i := sort.Search(len(rows), func(i int) bool { return rows[i].from > line }) - 1
	covers := func(i int) bool {
		if i < 0 || i >= len(rows) {
			return false
		}
		from, to := liveExtent(rows[i].Block)
		return from <= line && line <= to
	}
	before := false
	if i < 0 || rows[i].to < line {
		switch {
		case covers(i):
		case covers(i + 1):
			i, before = i+1, true
		default:
			return 0, false
		}
	}
	y, ok := top(i)
	if !ok {
		return 0, false
	}
	r, at := &rows[i], v.Md.spots[i]
	switch lines := r.Kind == MdRowCode || r.Kind == MdRowTable; {
	case before, !lines && line == r.from:
		return y + at.top + l.half, true
	case lines && line == r.from:
		return y + at.mid, true
	case at.bottom == 0:
		return 0, false
	case line >= r.to:
		return y + at.bottom - l.half, true
	}
	return y + at.top + (at.bottom-at.top)*(line-r.from)/(r.to-r.from+1), true
}

func (l *mdLive) holdPin(u *CodeView, gtx layout.Context, wt core.Worktree) {
	pin := l.pin
	l.pin = livePin{}
	if !pin.on || !l.drag.moved && l.st.Caret().Line != pin.at.Line {
		return
	}
	row, t, ok := l.textAt(l.pane.Md.rows, pin.at.Line)
	if !ok {
		return
	}
	t = l.selLines().shows(t)
	if l.drag.moved {
		l.slackTop, l.slackBottom = 0, 0
	}
	g, _, ok := l.geom(u, gtx, wt, row, t)
	if !ok {
		return
	}
	box := g.caretBox(l.st.Buf, t.snap(l.st.Buf, pin.at), 1)
	pos := &l.pane.Md.list.Position
	pos.First, pos.Offset, pos.BeforeEnd = row, g.at.Y+(box.Min.Y+box.Max.Y)/2-pin.y, true
	if l.drag.moved {
		l.makeSlack(u, gtx, wt, row, -pos.Offset)
	}
}

func (l *mdLive) into(u *CodeView, gtx layout.Context, wt core.Worktree, p buffer.Pos) {
	l.setCaret(p)
	l.sync()
	row, t, q, ok := l.caret()
	if !ok {
		return
	}
	g, _, ok := l.geom(u, gtx, wt, row, t)
	if !ok {
		return
	}
	v := g.view(l.st.Buf)
	_, line := g.l.place(v.offset(q))
	l.setCaret(t.land(v.pos(g.l.near(line, max(l.goal, 0)-g.left()))))
}

func (u *CodeView) liveRow() *mdLive {
	m := u.MdRef()
	if m.live == nil || m.sink == nil || m.sink.all {
		return nil
	}
	return m.live
}

func (l *mdLive) noteBox(row int, b markdown.Block, at, size image.Point) {
	if l.boxes == nil {
		l.boxes = map[int][]liveBox{}
	}
	l.boxes[row] = append(l.boxes[row], liveBox{at: image.Rectangle{Min: at, Max: at.Add(size)}, block: b})
}

func (u *CodeView) liveControl(at image.Rectangle) {
	l := u.liveRow()
	if l == nil {
		return
	}
	if l.controls == nil {
		l.controls = map[int][]image.Rectangle{}
	}
	row := u.MdRef().sink.row
	l.controls[row] = append(l.controls[row], at.Add(u.proseOrigin()))
}

func (l *mdLive) fold(u *CodeView, id string, line int) *uiview.MdFold {
	f, ok := l.folds[line]
	if !ok {
		f = &uiview.MdFold{Open: u.MdRef().Fold(id).Open}
		l.folds[line] = f
	}
	return f
}

func (l *mdLive) moveKept(after, by int) {
	if by != 0 {
		l.folds, l.wides = movedLines(l.folds, after, by), movedLines(l.wides, after, by)
	}
}

func movedLines[T any](kept map[int]T, after, by int) map[int]T {
	if len(kept) == 0 {
		return kept
	}
	moved := make(map[int]T, len(kept))
	for line, k := range kept {
		if line > after {
			line += by
		}
		moved[line] = k
	}
	return moved
}

func (l *mdLive) closedAt(u *CodeView, gtx layout.Context, i int, p f32.Point) (buffer.Pos, bool) {
	r := &l.pane.Md.rows[i]
	if r.isOpen() {
		return buffer.Pos{}, false
	}
	at := pt(p)
	switch {
	case r.Block.HTMLFrom > 0:
	case r.Kind == MdRowTable:
		return buffer.Pos{Line: r.from - 1}, true
	case r.Kind == MdRowCode:
		return l.codeAt(i, r, at), true
	default:
		for _, b := range l.boxes[i] {
			if at.Y < b.at.Min.Y || at.Y >= b.at.Max.Y {
				continue
			}
			if b.block.Kind == markdown.Details {
				for _, g := range l.geoms {
					if y := at.Y - g.at.Y; g.row == i && y >= 0 && y < g.l.Size.Y {
						return g.view(l.st.Buf).pos(g.l.near(g.l.lineOf(y), at.X-g.at.X)), true
					}
				}
			}
			return l.boxAt(u, gtx, b, at), true
		}
		if stops := rowStops(l.st.Buf, r, true); len(stops) == 0 || stops[0].kind != liveClosed || len(rowTexts(l.st.Buf, r)) > 0 {
			return buffer.Pos{}, false
		}
	}
	return rowStops(l.st.Buf, r, true)[0].from, true
}

func (l *mdLive) codeAt(i int, r *MdRow, at image.Point) buffer.Pos {
	col := 0
	if g, ok := l.pane.Md.geoms[mdPartKey{core.SideNew, i, 0}]; ok {
		col = g.layout.PosAt(at.Sub(g.origin))
	}
	return l.codePos(r.from, MdCodeLine(*r), col)
}

func (l *mdLive) codePos(line int, text string, col int) buffer.Pos {
	n := 0
	for _, c := range text {
		w := 1
		if c == '\t' {
			w = utf8.RuneCountInString(mdExpandTabs("\t"))
		}
		if col*2 < w {
			break
		}
		col -= w
		n++
		if col <= 0 {
			break
		}
	}
	written := l.st.Buf.Line(line - 1)
	if strings.HasSuffix(written, text) {
		n += utf8.RuneCountInString(written) - utf8.RuneCountInString(text)
	}
	return buffer.Pos{Line: line - 1, Col: min(n, l.st.Buf.LineLen(line-1))}
}

func (l *mdLive) boxAt(u *CodeView, gtx layout.Context, b liveBox, at image.Point) buffer.Pos {
	from, _ := liveExtent(b.block)
	if b.block.Kind != markdown.Code || b.block.TextLine == 0 || isDiagram(b.block.Lang) || b.block.HTMLFrom > 0 {
		return buffer.Pos{Line: from - 1}
	}
	st := u.mdFileStyle()
	size := st.PreSize()
	lines := strings.Split(b.block.Text, "\n")
	n := max(at.Y-b.at.Min.Y-EmPx(gtx, size, st.Pre.PadY), 0) / max(EmPx(gtx, size, st.Pre.Line), 1)
	n = min(n, len(lines)-1)
	advance := max(u.strut(gtx, st.Mono, size).advance.Round(), 1)
	col := (max(at.X-b.at.Min.X-EmPx(gtx, size, st.Pre.PadX), 0) + advance/2) / advance
	return l.codePos(b.block.TextLine+n, lines[n], col)
}

func (l *mdLive) controlAt(i int, p f32.Point) bool {
	return slices.ContainsFunc(l.controls[i], func(r image.Rectangle) bool { return pt(p).In(r) })
}

func (u *CodeView) liveOpen(gtx layout.Context, id string, l *mdLive, t liveText, width int, first, last bool) layout.Dimensions {
	st := u.mdStyle()
	size := st.OpenSize()
	pad := image.Pt(EmPx(gtx, size, st.Open.PadX), 0)
	bottom := 0
	if first {
		pad.Y = EmPx(gtx, size, st.Open.PadY)
	}
	if last {
		bottom = EmPx(gtx, size, st.Open.PadY)
	}
	w := l.wideOf(t)
	w.fit(l, t, max(width-2*pad.X, 0), max(u.strut(gtx, st.Mono, size).advance.Ceil(), 1))
	d, lines := u.liveWideLines(gtx, l, w, pad, width, func(gtx layout.Context) layout.Dimensions {
		return u.liveText(gtx, id, l, t, st.OpenInk)
	})
	box := image.Pt(width, pad.Y+d.Size.Y+bottom)
	edge := theme.Border
	if st.Open.NoEdge {
		edge = st.Open.Fill
	}
	boxSlice(gtx, box, first, last, st.Open.Fill, edge, gtx.Dp(st.Open.Radius))
	lines.Add(gtx.Ops)
	return layout.Dimensions{Size: box}
}
