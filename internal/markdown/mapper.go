package markdown

import (
	"bytes"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"

	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
)

type mapper struct {
	src []byte
	ls  lines

	segs  *text.Segments
	seg   int
	cur   int
	spans []*Span
	bad   bool

	inside []container
	nodes  []docNode

	lastLine, lastOff, lastCol int
}

type container struct {
	quote                  bool
	line, off, col, indent int
}

type docNode struct {
	line, blocks int
	joined       bool
}

func newMapper(src []byte, ls lines) *mapper {
	return &mapper{src: src, ls: ls, segs: text.NewSegments(), lastLine: -1}
}

func (m *mapper) pos(off int) buffer.Pos {
	line := m.ls.line(off) - 1
	start, end := m.ls.starts[line], m.lineEnd(line+1)
	off = min(off, end)
	if line != m.lastLine || off < m.lastOff {
		m.lastLine, m.lastOff, m.lastCol = line, start, 0
	}
	m.lastCol += utf8.RuneCount(m.src[m.lastOff:off])
	m.lastOff = off
	return buffer.Pos{Line: line, Col: m.lastCol}
}

func (m *mapper) rng(from, to int) buffer.Range {
	start := m.pos(from)
	return buffer.Range{Start: start, End: m.pos(to)}
}

func (m *mapper) lineEnd(n int) int {
	end := len(m.src)
	if n < len(m.ls.starts) {
		end = m.ls.starts[n]
	}
	start := m.ls.starts[n-1]
	if end > start && m.src[end-1] == '\n' {
		end--
		if end > start && m.src[end-1] == '\r' {
			end--
		}
	}
	return end
}

func (m *mapper) begin(n ast.Node) {
	if m == nil {
		return
	}
	m.segs, m.seg, m.cur, m.spans, m.bad = n.Lines(), 0, 0, nil, false
	if m.segs == nil {
		m.segs = text.NewSegments()
	}
	if m.segs.Len() > 0 {
		m.cur = m.segs.At(0).Start
	}
}

func (m *mapper) finish(in ...[]Inline) *BlockSource {
	if m == nil {
		return nil
	}
	if m.bad {
		for _, run := range in {
			for i := range run {
				run[i].Src = nil
			}
		}
		return nil
	}
	return &BlockSource{Spans: m.spans}
}

func (m *mapper) to(off int) {
	m.cur = off
	for m.seg+1 < m.segs.Len() {
		if next := m.segs.At(m.seg + 1).Start; off < next && off < m.segs.At(m.seg).Stop {
			return
		} else if off < next {
			m.cur = next
		}
		m.seg++
	}
}

func (m *mapper) nextLine() {
	if m.segs.Len() > 0 {
		m.to(max(m.cur, m.segs.At(m.seg).Stop))
	}
}

func (m *mapper) eat(s string) buffer.Range {
	from := m.cur
	if !bytes.HasPrefix(m.src[from:], []byte(s)) {
		m.bad = true
		return m.rng(from, from)
	}
	r := m.rng(from, from+len(s))
	m.to(from + len(s))
	return r
}

func (m *mapper) open(kind SpanKind, mark string, st style) (*Span, style) {
	if m == nil {
		return nil, st
	}
	sp := &Span{Kind: kind, Open: m.eat(mark)}
	sp.Close = buffer.Range{Start: sp.Open.End, End: sp.Open.End}
	m.spans = append(m.spans, sp)
	st.spans = append(slices.Clip(st.spans), sp)
	return sp, st
}

func (m *mapper) close(sp *Span, mark string) {
	if m != nil {
		sp.Close = m.eat(mark)
	}
}

func (m *mapper) openDelims(n ast.Node, st style) (*Span, style, string) {
	if m == nil {
		return nil, st, ""
	}
	if m.cur >= len(m.src) {
		m.bad = true
		return &Span{}, st, ""
	}
	kind, width := SpanStrike, 1
	if e, ok := n.(*ast.Emphasis); ok {
		kind, width = SpanItalic, e.Level
		if width >= 2 {
			kind = SpanBold
		}
	} else if _, inner := n.FirstChild().(*east.Strikethrough); !inner && bytes.HasPrefix(m.src[m.cur:], []byte("~~")) {
		width = 2
	}
	c := m.src[m.cur]
	if c != '*' && c != '_' && c != '~' {
		m.bad = true
	}
	mark := string(bytes.Repeat([]byte{c}, width))
	sp, st := m.open(kind, mark, st)
	return sp, st, mark
}

func (m *mapper) piece(s string, from, to int, st style) *Source {
	return &Source{Pieces: []Piece{{Len: utf8.RuneCountInString(s), Range: m.rng(from, to), Atomic: true, Spans: st.spans}}}
}

func (m *mapper) copied(src *Source, n, from, to int, st style) int {
	if from >= to {
		return 0
	}
	runes := utf8.RuneCount(m.src[from:to])
	start := m.pos(from)
	end := start
	end.Col += runes
	src.add(Piece{At: n, Len: runes, Range: buffer.Range{Start: start, End: end}, Spans: st.spans})
	return runes
}

func (m *mapper) text(n *ast.Text, st style) (string, *Source) {
	from, size := n.Segment.Start, n.Segment.Stop-n.Segment.Start
	if from < m.cur {
		if m.cur+size > len(m.src) || !bytes.Equal(m.src[from:from+size], m.src[m.cur:m.cur+size]) {
			m.bad = true
			return string(n.Segment.Value(m.src)), nil
		}
		from = m.cur
	}
	if n.Segment.Padding > 0 {
		m.bad = true
	}
	to := from + size
	src := &Source{}
	var out []byte
	runes, start := 0, from
	for i := from; i < to; {
		s, width := unescaped(m.src[i:to])
		if width == 0 {
			i++
			continue
		}
		out = append(out, m.src[start:i]...)
		runes += m.copied(src, runes, start, i, st)
		out = append(out, s...)
		count := utf8.RuneCountInString(s)
		src.add(Piece{At: runes, Len: count, Range: m.rng(i, i+width), Atomic: true, Spans: st.spans})
		runes += count
		i += width
		start = i
	}
	out = append(out, m.src[start:to]...)
	m.copied(src, runes, start, to, st)
	m.to(to)
	return string(out), src
}

func unescape(s []byte) string {
	if !bytes.ContainsAny(s, `\&`) {
		return string(s)
	}
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); {
		if drawn, width := unescaped(s[i:]); width > 0 {
			out = append(out, drawn...)
			i += width
			continue
		}
		out = append(out, s[i])
		i++
	}
	return string(out)
}

func unescaped(s []byte) (string, int) {
	switch {
	case len(s) < 2:
	case s[0] == '\\' && util.IsPunct(s[1]):
		return string(s[1:2]), 2
	case s[0] == '&':
		m := entityRE.FindSubmatch(s)
		if m == nil {
			break
		}
		if name := string(m[3]); name != "" {
			if e, ok := util.LookUpHTML5EntityByName(name); ok {
				return string(e.Characters), len(m[0])
			}
			break
		}
		digits, base := m[1], 10
		if len(digits) == 0 {
			digits, base = m[2], 16
		}
		v, _ := strconv.ParseInt(string(digits), base, 32)
		if v == 0 {
			v = utf8.RuneError
		}
		return string(rune(v)), len(m[0])
	}
	return "", 0
}

var entityRE = regexp.MustCompile(`^&(?:#([0-9]{1,7})|#[xX]([0-9a-fA-F]{1,6})|([0-9A-Za-z]+));`)

func (m *mapper) lineBreak(s string, st style) *Source {
	if m == nil {
		return nil
	}
	from := m.cur
	m.nextLine()
	return m.piece(s, from, m.cur, st)
}

func (m *mapper) skipBreak() {
	if m != nil {
		m.nextLine()
	}
}

func (m *mapper) raw(segs []text.Segment, st style) *Source {
	src := &Source{}
	runes := 0
	for i, seg := range segs {
		from, to := seg.Start, seg.Stop
		if seg.Padding > 0 {
			m.bad = true
		}
		if i > 0 && from == segs[i-1].Stop+1 && m.src[from-1] == '\\' && from < to {
			src.add(Piece{At: runes, Len: 1, Range: m.rng(from-1, from+1), Atomic: true, Spans: st.spans})
			runes++
			from++
		}
		end := to
		if end > from && m.src[end-1] == '\n' {
			end--
		}
		if end > from && m.src[end-1] == '\r' && end < len(m.src) && m.src[end] == '\n' {
			end--
		}
		runes += m.copied(src, runes, from, end, st)
		m.to(to)
		if end < to {
			if m.src[to-1] != '\n' {
				m.nextLine()
			}
			src.add(Piece{At: runes, Len: to - end, Range: m.rng(end, m.cur), Atomic: true, Spans: st.spans})
			runes += to - end
		}
	}
	return src
}

func (m *mapper) codeSpan(segs []text.Segment, st style) *Source {
	ticks := 0
	for m.cur+ticks < len(m.src) && m.src[m.cur+ticks] == '`' {
		ticks++
	}
	if ticks == 0 || len(segs) == 0 {
		m.bad = true
		return nil
	}
	mark := string(m.src[m.cur : m.cur+ticks])
	sp, st := m.open(SpanCode, mark, st)
	src := m.raw(segs, st)
	if at := bytes.IndexByte(m.src[m.cur:], '`'); at >= 0 {
		m.to(m.cur + at)
	}
	m.close(sp, mark)
	return src
}

func (m *mapper) autoLink(label string, st style) *Source {
	mark, end := "", ""
	if m.cur < len(m.src) && m.src[m.cur] == '<' {
		mark, end = "<", ">"
	}
	sp, st := m.open(SpanURL, mark, st)
	from := m.cur
	m.eat(label)
	src := &Source{}
	m.copied(src, 0, from, from+len(label), st)
	if m.bad {
		return nil
	}
	m.close(sp, end)
	return src
}

func (m *mapper) closeLink(sp *Span, ref *ast.ReferenceLink) {
	if m == nil {
		return
	}
	sp.Ref = ref != nil
	from := m.cur
	if m.bad || from >= len(m.src) || m.src[from] != ']' {
		m.bad = true
		return
	}
	end := from + 1
	if ref == nil || ref.Type != ast.ReferenceLinkShortcut {
		var ok bool
		if end, ok = m.linkEnd(end, ref != nil); !ok {
			m.bad = true
			return
		}
	}
	sp.Close = m.rng(from, end)
	m.to(end)
}

func (m *mapper) linkEnd(at int, label bool) (int, bool) {
	r := text.NewBlockReader(m.src, m.segs)
	seg := m.segs.At(m.seg)
	r.SetPosition(m.seg, seg.WithStart(at))
	closure := text.FindClosureOptions{Newline: true, Advance: true}
	if label {
		if r.Peek() != '[' {
			return 0, false
		}
		r.Advance(1)
		segs, ok := r.FindClosure('[', ']', closure)
		if !ok || segs.Len() == 0 {
			return 0, false
		}
		return segs.At(segs.Len()-1).Stop + 1, true
	}
	closed := func() (int, bool) {
		r.SkipSpaces()
		_, pos := r.Position()
		return pos.Start + 1, r.Peek() == ')'
	}
	if r.Peek() != '(' {
		return 0, false
	}
	r.Advance(1)
	if end, ok := closed(); ok {
		return end, true
	}
	line, _ := r.PeekLine()
	r.Advance(destination(line))
	if end, ok := closed(); ok {
		return end, true
	}
	open := r.Peek()
	shut := open
	switch open {
	case '"', '\'':
	case '(':
		shut = ')'
	default:
		return 0, false
	}
	r.Advance(1)
	if _, ok := r.FindClosure(open, shut, closure); !ok {
		return 0, false
	}
	return closed()
}

func destination(line []byte) int {
	depth := 0
	angle := len(line) > 0 && line[0] == '<'
	for i := 0; i < len(line); i++ {
		switch c := line[i]; {
		case c == '\\' && i+1 < len(line) && util.IsPunct(line[i+1]):
			i++
		case angle:
			if c == '>' {
				return i + 1
			}
		case c == '(':
			depth++
		case c == ')':
			if depth--; depth < 0 {
				return i
			}
		case util.IsSpace(c):
			return i
		}
	}
	return len(line)
}

type imageAt struct {
	from int
	span *Span
}

func (m *mapper) image(st style) (imageAt, style) {
	if m == nil {
		return imageAt{}, st
	}
	at := imageAt{from: m.cur}
	at.span, st = m.open(SpanImage, "![", st)
	return at, st
}

func (m *mapper) quietly(read func() []Inline) []Inline {
	if m == nil {
		return read()
	}
	n := len(m.spans)
	in := read()
	m.spans = m.spans[:n]
	return in
}

func (m *mapper) closeImage(at imageAt, n *ast.Image, s string, st style) *Source {
	if m == nil {
		return nil
	}
	m.closeLink(at.span, n.Reference)
	if m.bad {
		return nil
	}
	return m.piece(s, at.from, m.cur, st)
}

func (m *mapper) tag(kind SpanKind, n *ast.RawHTML, st style) (*Span, style) {
	if m == nil {
		return nil, st
	}
	from := m.cur
	if n.Segments.Len() == 0 || n.Segments.At(0).Start != from {
		m.bad = true
		return &Span{}, st
	}
	end := n.Segments.At(n.Segments.Len() - 1).Stop
	sp := &Span{Kind: kind, Open: m.rng(from, end)}
	sp.Close = buffer.Range{Start: sp.Open.End, End: sp.Open.End}
	m.spans = append(m.spans, sp)
	m.to(end)
	st.spans = append(slices.Clip(st.spans), sp)
	return sp, st
}

type openTag struct {
	name string
	span *Span
}

func (m *mapper) closeTag(name string, open []openTag, n *ast.RawHTML, st style) ([]openTag, style) {
	if m == nil {
		return nil, st
	}
	end, _ := m.tag(SpanHTML, n, st)
	for i := len(open) - 1; i >= 0 && !m.bad; i-- {
		if open[i].name != name {
			continue
		}
		m.spans = m.spans[:len(m.spans)-1]
		sp := open[i].span
		sp.Close = end.Open
		st.spans = slices.DeleteFunc(slices.Clone(st.spans), func(s *Span) bool { return s == sp })
		return slices.Delete(open, i, i+1), st
	}
	return open, st
}

func (m *mapper) tagPiece(kind SpanKind, n *ast.RawHTML, s string, st style) *Source {
	if m == nil {
		return nil
	}
	from := m.cur
	_, st = m.tag(kind, n, st)
	return m.piece(s, from, m.cur, st)
}

func (m *mapper) unknownTag(n *ast.RawHTML, raw string, asWritten bool, st style) *Source {
	if m == nil {
		return nil
	}
	if n.Segments.Len() == 0 || n.Segments.At(0).Start != m.cur {
		m.bad = true
		return nil
	}
	if asWritten {
		return m.raw(n.Segments.Sliced(0, n.Segments.Len()), st)
	}
	from := m.cur
	m.to(n.Segments.At(n.Segments.Len() - 1).Stop)
	return m.piece(raw, from, m.cur, st)
}

func (m *mapper) endTags(open []openTag) {
	if len(open) == 0 {
		return
	}
	end := m.pos(m.cur)
	for _, t := range open {
		t.span.Close = buffer.Range{Start: end, End: end}
	}
}

var taskRE = regexp.MustCompile(`^\[[\sxX]\]\s*`)

func (m *mapper) skipTask() {
	if m == nil {
		return
	}
	box := taskRE.Find(m.src[m.cur:m.segs.At(m.seg).Stop])
	if box == nil {
		m.bad = true
	}
	m.to(m.cur + len(box))
}

func (m *mapper) node(n ast.Node, line, blocks int, inDetails bool) {
	joined := inDetails
	if prev := n.PreviousSibling(); prev != nil && strings.TrimSpace(m.ls.text(line-1)) != "" {
		joined = joined || prev.Kind() == ast.KindLinkReferenceDefinition || prev.Kind() == east.KindTable || n.Kind() == east.KindTable
	}
	m.nodes = append(m.nodes, docNode{line: line, blocks: blocks, joined: joined})
}

func (m *mapper) lineOf(n ast.Node) int {
	if _, ok := n.(*east.Table); ok && n.HasChildren() {
		n = n.FirstChild()
	}
	if m == nil || n.Pos() < 0 {
		return 0
	}
	line := m.ls.line(min(n.Pos(), max(len(m.src)-1, 0)))
	if line > 1 && n.Pos()-m.ls.starts[line-1] < 3 {
		off, col, ok := m.content(line - 1)
		if rest := 4 - col%4; ok && rest < 4 && off < len(m.src) && m.src[off] == '\t' {
			if at, _ := m.blanks(line-1, off, col, 1<<30); at+rest == n.Pos() {
				return line - 1
			}
		}
	}
	return line
}

func (m *mapper) content(n int) (off, col int, ok bool) {
	if n < 1 || n > len(m.ls.starts) {
		return 0, 0, false
	}
	off = m.ls.starts[n-1]
	for _, c := range m.inside {
		switch {
		case c.quote:
			if _, off, col, ok = m.quoteMark(n, off, col); !ok {
				return 0, 0, false
			}
		case n < c.line:
			return 0, 0, false
		case n == c.line:
			off, col = c.off, c.col
		default:
			var width int
			if off, width = m.blanks(n, off, col, c.indent); width < c.indent && off < m.lineEnd(n) {
				return 0, 0, false
			}
			col += width
		}
	}
	return off, col, true
}

func (m *mapper) blanks(n, off, col, limit int) (end, width int) {
	stop := m.lineEnd(n)
	for ; off < stop && width < limit; off++ {
		w := 1
		if m.src[off] == '\t' {
			w = 4 - (col+width)%4
		} else if m.src[off] != ' ' {
			break
		}
		if width+w > limit {
			return off, limit
		}
		width += w
	}
	return off, width
}

func (m *mapper) quoteMark(n, off, col int) (from, end, endCol int, ok bool) {
	off, width := m.blanks(n, off, col, 3)
	if off >= m.lineEnd(n) || m.src[off] != '>' {
		return 0, 0, 0, false
	}
	end, after := m.blanks(n, off+1, col+width+1, 1)
	return off, end, col + width + 1 + after, true
}

func (m *mapper) into(c container, read func() []Block) []Block {
	if m == nil {
		return read()
	}
	m.inside = append(m.inside, c)
	defer func() { m.inside = m.inside[:len(m.inside)-1] }()
	return read()
}

func (m *mapper) quote(q *Block) {
	if m == nil {
		return
	}
	q.Src = &BlockSource{}
	for n := q.From; ; n++ {
		off, col, ok := m.content(n)
		from, end := 0, 0
		if ok {
			from, end, _, ok = m.quoteMark(n, off, col)
		}
		switch {
		case ok:
			if end == from+1 && end < m.lineEnd(n) && m.src[end] == '\t' {
				end++
			}
			q.Src.Marks = append(q.Src.Marks, Mark{MarkQuote, m.rng(from, end)})
			q.To = max(q.To, n)
		case n > q.To:
			return
		}
	}
}

func (m *mapper) item(it ast.Node, line int) ([]Mark, container) {
	if m == nil {
		return nil, container{}
	}
	off, col, ok := m.content(line)
	c := container{line: line, off: off, col: col, indent: it.(*ast.ListItem).Offset}
	if !ok {
		return nil, c
	}
	end := m.lineEnd(line)
	from, width := m.blanks(line, off, col, 1<<30)
	at := from
	for at < end && m.src[at] >= '0' && m.src[at] <= '9' {
		at++
	}
	if at >= end || !bytes.ContainsRune([]byte("-+*.)"), rune(m.src[at])) {
		return nil, c
	}
	at++
	col += width + at - from
	after, blanks := m.blanks(line, at, col, 5)
	if after == end || blanks > 4 {
		after, blanks = m.blanks(line, at, col, 1)
	}
	c.off, c.col = after, col+blanks
	marks := []Mark{{MarkItem, m.rng(from, after)}}
	if first := it.FirstChild(); first != nil {
		if _, ok := first.FirstChild().(*east.TaskCheckBox); ok && first.Lines().Len() > 0 {
			box := first.Lines().At(0).Start
			if found := taskRE.Find(m.src[box:max(box, end)]); found != nil {
				marks = append(marks, Mark{MarkTask, m.rng(box, box+len(found))})
			}
		}
	}
	return marks, c
}

func (m *mapper) heading(b *Block, n *ast.Heading) (underlined bool) {
	hashes := func(off int) int {
		for off < len(m.src) && m.src[off] == '#' {
			off++
		}
		return off
	}
	isBlank := func(off int) bool { return m.src[off] == ' ' || m.src[off] == '\t' || m.src[off] == '\r' }
	mark := func(kind MarkKind, from, to int) {
		if b.Src != nil {
			b.Src.Marks = append(b.Src.Marks, Mark{kind, m.rng(from, to)})
		}
	}
	line := m.lineOf(n)
	start, end := 0, m.lineEnd(line)
	if n.Lines().Len() == 0 {
		off, col, ok := m.content(line)
		if !ok {
			return false
		}
		start, _ = m.blanks(line, off, col, 3)
	} else {
		start = n.Lines().At(0).Start
		for start > 0 && isBlank(start-1) {
			start--
		}
		for start > 0 && m.src[start-1] == '#' {
			start--
		}
		if m.src[start] != '#' || start == n.Lines().At(0).Start {
			last := n.Lines().At(n.Lines().Len() - 1)
			under := m.ls.line(max(last.Stop-1, last.Start)) + 1
			off, col, ok := m.content(under)
			if !ok {
				return false
			}
			from, _ := m.blanks(under, off, col, 3)
			to := m.lineEnd(under)
			for to > from && isBlank(to-1) {
				to--
			}
			if from == to || len(bytes.Trim(m.src[from:to], "=")) > 0 && len(bytes.Trim(m.src[from:to], "-")) > 0 {
				return false
			}
			mark(MarkUnderline, from, to)
			return true
		}
	}
	after := hashes(start)
	for after < end && isBlank(after) {
		after++
	}
	mark(MarkHeading, start, after)
	if n.Lines().Len() > 0 {
		after = n.Lines().At(0).Stop
	}
	for end > after && isBlank(end-1) {
		end--
	}
	if end > after {
		mark(MarkHeadingEnd, after, end)
	}
	return false
}

func (m *mapper) fenced(n *ast.FencedCodeBlock, line int) (from, to, text int) {
	from, text = line, line+1
	to = from + n.Lines().Len()
	if off, col, ok := m.content(to + 1); ok {
		off, _ = m.blanks(to+1, off, col, 3)
		if rest := m.src[off:m.lineEnd(to+1)]; bytes.HasPrefix(rest, []byte("```")) || bytes.HasPrefix(rest, []byte("~~~")) {
			to++
		}
	}
	return from, to, text
}
