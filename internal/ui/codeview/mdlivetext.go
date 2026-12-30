package codeview

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/markdown"
)

type liveKind int

const (
	liveProse liveKind = iota
	liveHead
	liveBlank
	liveSource
	liveOpen
	liveClosed
)

func (k liveKind) written() bool { return k >= liveSource }

const (
	markBlank markdown.MarkKind = -1 - iota
	markInner
	markSource
	markOpen
)

func liveBlock(kind markdown.MarkKind, r buffer.Range) markdown.Block {
	return markdown.Block{Kind: markdown.Paragraph, From: r.Start.Line + 1, To: r.End.Line + 1,
		Src: &markdown.BlockSource{Marks: []markdown.Mark{{Kind: kind, Range: r}}}}
}

type liveText struct {
	kind     liveKind
	block    markdown.Block
	from, to buffer.Pos
	shown    bool
	body     buffer.Pos
	trail    []buffer.Range
	byWord   bool
	item     *markdown.Item
	quote    []buffer.Range
}

func (t liveText) asSource() liveText {
	if !t.shown {
		t.shown, t.body = true, t.from
		t.from.Col = 0
	}
	return t
}

func (t liveText) plain() liveText {
	if t.shown {
		t.shown, t.from = false, t.body
	}
	return t
}

func (t liveText) start() buffer.Pos { return t.plain().from }

func (t liveText) land(p buffer.Pos) buffer.Pos {
	if at := t.start(); p.Less(at) {
		return at
	}
	return p
}

func liveTextOf(buf *buffer.Buffer, b markdown.Block) (t liveText, ok bool) {
	if b.Src == nil || b.Kind != markdown.Paragraph && b.Kind != markdown.Heading || picturesOnly(b) {
		return t, false
	}
	t.block = b
	if kind, ok := liveMark(b); ok {
		r := b.Src.Marks[0].Range
		t.from, t.to = r.Start, r.End
		switch {
		case kind == markBlank:
			t.kind = liveBlank
			return t, true
		case r.End.Line >= buf.LineCount():
			return t, false
		case kind == markOpen:
			t.kind = liveOpen
		default:
			t.kind = liveSource
		}
		t.to.Col = buf.LineLen(t.to.Line)
		return t, true
	}
	if b.To > buf.LineCount() {
		return t, false
	}
	first := false
	start := func(p buffer.Pos) {
		if !first || p.Less(t.from) {
			t.from, first = p, true
		}
	}
	if b.Kind == markdown.Heading {
		t.kind = liveHead
		if len(b.Src.Marks) > 0 {
			start(b.Src.Marks[0].Range.Start)
		}
	}
	for _, in := range b.Inlines {
		if in.Src == nil {
			return t, false
		}
		if len(in.Src.Pieces) > 0 {
			start(in.Src.Pieces[0].Range.Start)
			break
		}
	}
	if len(b.Src.Spans) > 0 {
		start(b.Src.Spans[0].Open.Start)
	}
	if !first {
		return t, false
	}
	t.to = buffer.Pos{Line: b.To - 1, Col: buf.LineLen(b.To - 1)}
	return t, true
}

type liveTile struct {
	at     buffer.Range
	text   string
	in     markdown.Inline
	kind   liveTileKind
	span   *markdown.Span
	closes bool
	tab    bool
}

type liveTileKind int

const (
	tileText liveTileKind = iota
	tileAtom
	tileMark
	tileHead
	tileGap
)

func (t liveText) tiles(buf *buffer.Buffer) []liveTile {
	if t.shown && !t.kind.written() {
		return append(writtenTiles(buf, buffer.Range{Start: t.from, End: t.body}), t.plain().tiles(buf)...)
	}
	if t.kind == liveBlank {
		return nil
	}
	if t.kind.written() {
		return writtenTiles(buf, buffer.Range{Start: t.from, End: t.to})
	}
	var out []liveTile
	for _, in := range t.block.Inlines {
		runes := []rune(in.Text)
		style := in
		style.Text, style.Src = "", nil
		for _, p := range in.Src.Pieces {
			tile := liveTile{at: p.Range, text: string(runes[p.At:min(p.At+p.Len, len(runes))]), in: style}
			if p.Atomic {
				tile.kind = tileAtom
			}
			out = append(out, tile)
		}
	}
	pieces := len(out)
	mark := func(tile liveTile) {
		if tile.at.Empty() {
			return
		}
		for _, p := range out[:pieces] {
			if tile.at.Start.Less(p.at.End) && p.at.Start.Less(tile.at.End) {
				return
			}
		}
		out = append(out, tile)
	}
	for _, s := range t.block.Src.Spans {
		if s.Kind != markdown.SpanImage {
			mark(liveTile{at: s.Open, kind: tileMark, span: s})
			mark(liveTile{at: s.Close, kind: tileMark, span: s, closes: true})
		}
	}
	if t.kind == liveHead {
		for _, m := range t.block.Src.Marks {
			mark(liveTile{at: m.Range, kind: tileHead, closes: m.Kind == markdown.MarkHeading})
		}
	}
	slices.SortStableFunc(out, func(a, b liveTile) int { return comparePos(a.at.Start, b.at.Start) })
	return t.withGaps(buf, out)
}

func writtenTiles(buf *buffer.Buffer, r buffer.Range) []liveTile {
	var out []liveTile
	at := r.Start
	for _, text := range strings.SplitAfter(buf.Slice(r), "\t") {
		text, tab := strings.CutSuffix(text, "\t")
		end := at
		for _, c := range text {
			end = posAfter(end, c)
		}
		if text != "" {
			out = append(out, liveTile{at: buffer.Range{Start: at, End: end}, text: text})
		}
		if at = end; tab {
			end = posAfter(at, '\t')
			out = append(out, liveTile{at: buffer.Range{Start: at, End: end}, text: mdExpandTabs("\t"), kind: tileAtom, tab: true})
			at = end
		}
	}
	return out
}

func comparePos(a, b buffer.Pos) int {
	switch {
	case a.Less(b):
		return -1
	case b.Less(a):
		return 1
	}
	return 0
}

func (t liveText) withGaps(buf *buffer.Buffer, tiles []liveTile) []liveTile {
	out := make([]liveTile, 0, len(tiles)+2)
	at := t.from
	gap := func(to buffer.Pos) {
		if !at.Less(to) {
			return
		}
		g := liveTile{at: buffer.Range{Start: at, End: to}, kind: tileGap}
		for _, s := range t.block.Src.Spans {
			if r := s.Range(); !at.Less(r.Start) && !r.End.Less(to) {
				g.span = s
			}
		}
		out = append(out, g)
	}
	for _, tile := range tiles {
		if tile.at.Start.Less(at) || t.to.Less(tile.at.End) {
			continue
		}
		gap(tile.at.Start)
		out = append(out, tile)
		at = tile.at.End
	}
	gap(t.to)
	for i := range out {
		if out[i].kind >= tileMark {
			out[i].text = buf.Slice(out[i].at)
		}
	}
	return out
}

func (t liveText) marksShow(r buffer.Range, p buffer.Pos) bool {
	if t.byWord {
		return strictly(r, p)
	}
	return !p.Less(r.Start) && !r.End.Less(p) || slices.Contains(t.trail, r)
}

func (t liveText) words() liveText {
	t.byWord = true
	return t
}

func (t liveText) left(p, q buffer.Pos) []buffer.Range {
	var out []buffer.Range
	if t.block.Src == nil || t.kind.written() {
		return nil
	}
	for _, s := range t.block.Src.Spans {
		if r := s.Range(); r.End.Less(q) && t.marksShow(r, p) {
			out = append(out, r)
		}
	}
	return out
}

func strictly(r buffer.Range, p buffer.Pos) bool { return r.Start.Less(p) && p.Less(r.End) }

type liveRun struct {
	at                   buffer.Range
	text                 string
	n                    int
	in                   markdown.Inline
	hidden, whole, faint bool
	closes               bool
}

type liveView struct {
	t    liveText
	runs []liveRun
}

func (t liveText) view(buf *buffer.Buffer, p buffer.Pos, in bool) liveView {
	return liveView{t: t, runs: liveRuns(buf, t, t.tiles(buf), p, in)}
}

func liveRuns(buf *buffer.Buffer, t liveText, tiles []liveTile, p buffer.Pos, in bool) []liveRun {
	out := make([]liveRun, 0, len(tiles)+1)
	add := func(r liveRun) {
		if !r.hidden {
			r.n = utf8.RuneCountInString(r.text)
		}
		out = append(out, r)
	}
	for i, tile := range tiles {
		run := liveRun{at: tile.at, text: tile.text, in: tile.in, closes: tile.closes}
		shown := true
		switch tile.kind {
		case tileText:
			run.faint = t.shown && tile.at.Start.Less(t.body) && !t.kind.written()
		case tileAtom:
			head, isBreak := breakHead(buf, tile)
			switch {
			case tile.tab:
				run.whole = true
			case t.shown && isBreak:
				for _, r := range shownBreak(buf, tile, head) {
					add(r)
				}
				continue
			case t.shown:
				run.text, run.faint = buf.Slice(tile.at), true
			case !in || !strictly(tile.at, p):
				run.whole = true
				if in && isBreak && betweenBars(buf, tile.at) {
					run.text = "\n"
				}
			case !isBreak:
				run.text, run.faint = buf.Slice(tile.at), true
			case !head.End.Less(p):
				add(liveRun{at: head, text: buf.Slice(head), in: tile.in, faint: true})
				run.at.Start, run.whole = head.End, true
			default:
				run.whole = true
			}
		case tileMark:
			shown, run.faint = t.shown || in && t.marksShow(tile.span.Range(), p), true
		case tileHead:
			shown, run.faint = t.shown || in, true
		case tileGap:
			last := i == len(tiles)-1
			under := t.kind == liveHead && strings.Contains(tile.text, "\n")
			shown = t.shown || in && (last || under || tile.span != nil && t.marksShow(tile.span.Range(), p) || strictly(tile.at, p))
		}
		run.hidden = !shown
		add(run)
	}
	return out
}

func shownBreak(buf *buffer.Buffer, tile liveTile, head buffer.Range) []liveRun {
	next := buffer.Pos{Line: tile.at.End.Line}
	lead := buffer.Range{Start: next, End: tile.at.End}
	runs := []liveRun{{at: head, text: buf.Slice(head), in: tile.in, faint: true}}
	if strings.TrimSpace(buf.Slice(lead)) == "" {
		return append(runs, liveRun{at: buffer.Range{Start: head.End, End: tile.at.End}, text: tile.text, in: tile.in, whole: true})
	}
	return append(runs,
		liveRun{at: buffer.Range{Start: head.End, End: next}, text: "\n", in: tile.in, whole: true},
		liveRun{at: lead, text: buf.Slice(lead), in: tile.in, faint: true})
}

func breakHead(buf *buffer.Buffer, tile liveTile) (buffer.Range, bool) {
	s := tile.at.Start
	if tile.at.End.Line == s.Line {
		return buffer.Range{}, false
	}
	return buffer.Range{Start: s, End: buffer.Pos{Line: s.Line, Col: buf.LineLen(s.Line)}}, true
}

func betweenBars(buf *buffer.Buffer, at buffer.Range) bool {
	_, over := barLead(buf.Line(at.Start.Line))
	_, under := barLead(buf.Line(at.End.Line))
	return over && under
}

func (v liveView) text() string {
	var b strings.Builder
	for _, r := range v.runs {
		if !r.hidden {
			b.WriteString(r.text)
		}
	}
	return b.String()
}

func (v liveView) runes() int {
	n := 0
	for _, r := range v.runs {
		n += r.n
	}
	return n
}

func (v liveView) offset(p buffer.Pos) int {
	n := 0
	for _, r := range v.runs {
		if !r.at.Start.Less(p) {
			return n
		}
		if p.Less(r.at.End) {
			if r.hidden || r.whole {
				return n
			}
			return n + runesTo(r, p)
		}
		n += r.n
	}
	return n
}

func runesTo(r liveRun, p buffer.Pos) int {
	at, n := r.at.Start, 0
	for _, c := range r.text {
		if !at.Less(p) {
			break
		}
		at = posAfter(at, c)
		n++
	}
	return n
}

func posAfter(p buffer.Pos, c rune) buffer.Pos {
	if c == '\n' {
		return buffer.Pos{Line: p.Line + 1}
	}
	return buffer.Pos{Line: p.Line, Col: p.Col + 1}
}

func (v liveView) pos(n int) buffer.Pos {
	at := v.t.from
	done := 0
	for i, r := range v.runs {
		if done == n {
			for _, h := range v.runs[i:] {
				if !h.hidden {
					break
				}
				if h.closes {
					at = h.at.End
				}
			}
			return at
		}
		if n < done+r.n {
			if r.whole {
				if n-done < r.n-(n-done) {
					return r.at.Start
				}
				return r.at.End
			}
			at = r.at.Start
			for _, c := range r.text {
				if done == n {
					break
				}
				at = posAfter(at, c)
				done++
			}
			return at
		}
		done += r.n
		at = r.at.End
	}
	return at
}

func (t liveText) snap(buf *buffer.Buffer, p buffer.Pos) buffer.Pos {
	if p.Less(t.from) {
		return t.from
	}
	if t.to.Less(p) {
		return t.to
	}
	if p = buf.ClampPos(p); t.kind.written() {
		return p
	}
	for _, tile := range t.tiles(buf) {
		if tile.kind == tileAtom && strictly(tile.at, p) {
			if t.shown && strings.TrimSpace(buf.Slice(buffer.Range{Start: buffer.Pos{Line: tile.at.End.Line}, End: tile.at.End})) != "" {
				return p
			}
			if head, isBreak := breakHead(buf, tile); isBreak && head.End.Less(p) {
				return tile.at.End
			}
		}
	}
	return p
}

func (t liveText) step(buf *buffer.Buffer, p buffer.Pos, dir int) (buffer.Pos, bool) {
	tiles := t.tiles(buf)
	look := func(at buffer.Pos) (int, string) {
		v := liveView{t: t, runs: liveRuns(buf, t, tiles, at, true)}
		return v.offset(at), v.text()
	}
	n, text := look(p)
	for q := p; ; {
		if dir > 0 {
			if !q.Less(t.to) {
				return p, false
			}
			if q.Col < buf.LineLen(q.Line) {
				q.Col++
			} else {
				q = buffer.Pos{Line: q.Line + 1}
			}
		} else {
			if !t.from.Less(q) {
				return p, false
			}
			if q.Col > 0 {
				q.Col--
			} else {
				q = buffer.Pos{Line: q.Line - 1, Col: buf.LineLen(q.Line - 1)}
			}
		}
		if !t.stands(buf, tiles, p, q) {
			continue
		}
		if m, other := look(q); m != n || other != text {
			return q, true
		}
	}
}

func (t liveText) stands(buf *buffer.Buffer, tiles []liveTile, p, q buffer.Pos) bool {
	for _, tile := range tiles {
		if tile.kind != tileAtom || !strictly(tile.at, q) {
			continue
		}
		if !strictly(tile.at, p) {
			return false
		}
		head, isBreak := breakHead(buf, tile)
		return !isBreak || !head.End.Less(q)
	}
	return true
}

func (t liveText) word(buf *buffer.Buffer, p buffer.Pos, dir int) (buffer.Pos, bool) {
	v := t.words().view(buf, p, true)
	n := v.offset(p)
	m := wordOffset(v.text(), n, dir)
	if m == n {
		return p, false
	}
	q := v.pos(m)
	if dir > 0 && !p.Less(q) || dir < 0 && !q.Less(p) {
		return t.step(buf, p, dir)
	}
	return q, true
}

func wordOffset(text string, n, dir int) int {
	drawn := buffer.New(strings.ReplaceAll(text, "\r", " "))
	at := buffer.Pos{}
	left := n
	for ; left > drawn.LineLen(at.Line) && at.Line < drawn.LineCount()-1; at.Line++ {
		left -= drawn.LineLen(at.Line) + 1
	}
	at.Col = left
	if dir > 0 {
		at = drawn.NextWordEnd(at)
	} else {
		at = drawn.PrevWordStart(at)
	}
	m := at.Col
	for l := range at.Line {
		m += drawn.LineLen(l) + 1
	}
	return m
}
