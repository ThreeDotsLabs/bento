package markdown

import (
	"bytes"
	"cmp"
	"slices"

	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

type SourceSpan struct {
	Start, End           int
	Bold, Italic, Strike bool
	Marker               bool
}

func SourceSpans(src string) []SourceSpan {
	all := []byte(src)
	skip := frontMatter(all)
	r := resolver{src: all[skip:]}
	doc := md.Parser().Parse(text.NewReader(r.src))
	var ranges []sourceRange
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		style, ok := sourceStyleOf(n)
		if !ok {
			return ast.WalkContinue, nil
		}
		from, to, width, ok := r.delimited(n)
		if !ok {
			return ast.WalkContinue, nil
		}
		ranges = append(ranges,
			sourceRange{from - width, from, styleMarker},
			sourceRange{from, to, style},
			sourceRange{to, to + width, styleMarker})
		return ast.WalkContinue, nil
	})
	spans := flatten(ranges, r.src)
	for i := range spans {
		spans[i].Start += skip
		spans[i].End += skip
	}
	return spans
}

const (
	styleBold = iota
	styleItalic
	styleStrike
	styleMarker
	styleCount
)

type sourceRange struct {
	from, to int
	style    int
}

func sourceStyleOf(n ast.Node) (int, bool) {
	switch n := n.(type) {
	case *ast.Emphasis:
		if n.Level >= 2 {
			return styleBold, true
		}
		return styleItalic, true
	case *east.Strikethrough:
		return styleStrike, true
	}
	return 0, false
}

type resolver struct {
	src []byte
}

func (r resolver) delimited(n ast.Node) (from, to, width int, ok bool) {
	if n.FirstChild() == nil {
		return 0, 0, 0, false
	}
	from, ok = r.start(n.FirstChild())
	if !ok {
		return 0, 0, 0, false
	}
	to, ok = r.end(n.LastChild())
	if !ok || to <= from {
		return 0, 0, 0, false
	}
	width = r.markerWidth(n, from)
	if width == 0 || !r.isMarker(from-width, from, r.src[from-1]) || !r.isMarker(to, to+width, r.src[from-1]) {
		return 0, 0, 0, false
	}
	return from, to, width, true
}

func (r resolver) markerWidth(n ast.Node, from int) int {
	if e, ok := n.(*ast.Emphasis); ok {
		return e.Level
	}
	width := 0
	for width < 2 && from-width > 0 && r.src[from-width-1] == '~' {
		width++
	}
	return width
}

func (r resolver) isMarker(from, to int, c byte) bool {
	if from < 0 || to > len(r.src) || (c != '*' && c != '_' && c != '~') {
		return false
	}
	for _, b := range r.src[from:to] {
		if b != c {
			return false
		}
	}
	return true
}

func (r resolver) start(n ast.Node) (int, bool) {
	switch n := n.(type) {
	case *ast.Text:
		return n.Segment.Start, true
	case *ast.Emphasis, *east.Strikethrough:
		from, _, width, ok := r.delimited(n)
		return from - width, ok
	case *ast.CodeSpan:
		from, _, ok := r.codeSpan(n)
		return from, ok
	case *ast.Link:
		return r.bracket(n, "[")
	case *ast.Image:
		return r.bracket(n, "![")
	case *ast.AutoLink:
		from, _, ok := r.autoLink(n)
		return from, ok
	case *ast.RawHTML:
		if n.Segments.Len() == 0 {
			return 0, false
		}
		return n.Segments.At(0).Start, true
	}
	return 0, false
}

func (r resolver) end(n ast.Node) (int, bool) {
	switch n := n.(type) {
	case *ast.Text:
		return n.Segment.Stop, true
	case *ast.Emphasis, *east.Strikethrough:
		_, to, width, ok := r.delimited(n)
		return to + width, ok
	case *ast.CodeSpan:
		_, to, ok := r.codeSpan(n)
		return to, ok
	case *ast.Link, *ast.Image:
		return r.linkEnd(n)
	case *ast.AutoLink:
		_, to, ok := r.autoLink(n)
		return to, ok
	case *ast.RawHTML:
		if n.Segments.Len() == 0 {
			return 0, false
		}
		return n.Segments.At(n.Segments.Len() - 1).Stop, true
	}
	return 0, false
}

func (r resolver) codeSpan(n *ast.CodeSpan) (from, to int, ok bool) {
	first, isText := n.FirstChild().(*ast.Text)
	last, isTextToo := n.LastChild().(*ast.Text)
	if !isText || !isTextToo {
		return 0, 0, false
	}
	from, to = first.Segment.Start, last.Segment.Stop
	if from > 1 && r.src[from-1] == ' ' && r.src[from-2] == '`' {
		from--
	}
	if to+1 < len(r.src) && r.src[to] == ' ' && r.src[to+1] == '`' {
		to++
	}
	ticks := 0
	for from > 0 && r.src[from-1] == '`' {
		from--
		ticks++
	}
	if ticks == 0 || !bytes.HasPrefix(r.src[to:], bytes.Repeat([]byte{'`'}, ticks)) {
		return 0, 0, false
	}
	return from, to + ticks, true
}

func (r resolver) bracket(n ast.Node, open string) (int, bool) {
	if n.FirstChild() == nil {
		return 0, false
	}
	from, ok := r.start(n.FirstChild())
	from -= len(open)
	if !ok || from < 0 || string(r.src[from:from+len(open)]) != open {
		return 0, false
	}
	return from, true
}

func (r resolver) linkEnd(n ast.Node) (int, bool) {
	if n.LastChild() == nil {
		return 0, false
	}
	at, ok := r.end(n.LastChild())
	if !ok || at >= len(r.src) || r.src[at] != ']' {
		return 0, false
	}
	at++
	if at >= len(r.src) {
		return at, true
	}
	switch r.src[at] {
	case '(':
		return r.closing(at, '(', ')')
	case '[':
		return r.closing(at, '[', ']')
	}
	return at, true
}

func (r resolver) closing(from int, open, shut byte) (int, bool) {
	depth := 0
	var quote byte
	for i := from; i < len(r.src); i++ {
		c := r.src[i]
		switch {
		case c == '\\':
			i++
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '<' && open == '(':
			quote = '>'
		case c == open:
			depth++
		case c == shut:
			depth--
			if depth == 0 {
				return i + 1, true
			}
		}
	}
	return 0, false
}

func (r resolver) autoLink(n *ast.AutoLink) (from, to int, ok bool) {
	label := n.Label(r.src)
	from = cap(r.src) - cap(label)
	to = from + len(label)
	if len(label) == 0 || from < 0 || to > len(r.src) || &r.src[from] != &label[0] {
		return 0, 0, false
	}
	if from > 0 && r.src[from-1] == '<' && to < len(r.src) && r.src[to] == '>' {
		return from - 1, to + 1, true
	}
	return from, to, true
}

func flatten(ranges []sourceRange, src []byte) []SourceSpan {
	type edge struct {
		at, style, delta int
	}
	edges := make([]edge, 0, 2*len(ranges))
	for _, r := range ranges {
		edges = append(edges, edge{r.from, r.style, 1}, edge{r.to, r.style, -1})
	}
	slices.SortStableFunc(edges, func(a, b edge) int { return cmp.Compare(a.at, b.at) })
	var out []SourceSpan
	var depth [styleCount]int
	for i, e := range edges {
		depth[e.style] += e.delta
		if i+1 == len(edges) || edges[i+1].at == e.at {
			continue
		}
		sp := SourceSpan{Bold: depth[styleBold] > 0, Italic: depth[styleItalic] > 0, Strike: depth[styleStrike] > 0}
		if depth[styleMarker] > 0 {
			sp = SourceSpan{Marker: true}
		}
		if sp == (SourceSpan{}) {
			continue
		}
		out = appendByLine(out, sp, e.at, edges[i+1].at, src)
	}
	return out
}

func appendByLine(out []SourceSpan, sp SourceSpan, from, to int, src []byte) []SourceSpan {
	for from < to {
		end := to
		if nl := bytes.IndexByte(src[from:to], '\n'); nl >= 0 {
			end = from + nl
		}
		if end > from {
			sp.Start, sp.End = from, end
			if n := len(out); n > 0 && out[n-1].End == from && sameSourceStyle(out[n-1], sp) {
				out[n-1].End = end
			} else {
				out = append(out, sp)
			}
		}
		from = end + 1
		for from < to && (src[from] == ' ' || src[from] == '\t' || src[from] == '>') {
			from++
		}
	}
	return out
}

func sameSourceStyle(a, b SourceSpan) bool {
	a.Start, a.End, b.Start, b.End = 0, 0, 0, 0
	return a == b
}

func frontMatter(src []byte) int {
	n, _ := frontMatterOf(src)
	return n
}
