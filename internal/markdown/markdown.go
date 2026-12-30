package markdown

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
	"golang.org/x/net/html"
)

type Kind int

const (
	Paragraph Kind = iota
	Heading
	List
	Code
	Quote
	Rule
	Table
	Details
	Suggestion
)

type Block struct {
	Kind               Kind
	Level              int
	Inlines            []Inline
	Lang, Text         string
	Start              int
	Ordered, Loose     bool
	Front              bool
	Nested             int
	Items              []Item
	Children           []Block
	Summary            string
	Rows               [][]Cell
	RowLines           []int
	Aligns             []Align
	From, To, TextLine int
	HTMLFrom, HTMLTo   int32
	Src                *BlockSource
}

type Item struct {
	Task     *bool
	Blocks   []Block
	From, To int
	Marks    []Mark
}

type Align int

const (
	AlignLeft Align = iota
	AlignCenter
	AlignRight
	AlignNone
)

type Cell []Inline

type Inline struct {
	Text                       string
	Bold, Italic, Strike, Code bool
	Link                       string
	Path                       string
	Image                      bool
	Alt                        string
	Width, Height              int
	Src                        *Source
}

var md = goldmark.New(goldmark.WithExtensions(extension.GFM))

func Parse(src string) []Block { return parse([]byte(src), true) }

func parse(src []byte, comment bool) []Block {
	doc := md.Parser().Parse(text.NewReader(src))
	if comment {
		breakLines(doc)
	}
	out := blocks(doc, src, newLines(src), 1, nil)
	markPaths(out, "")
	return out
}

func breakLines(doc ast.Node) {
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if t, ok := n.(*ast.Text); ok && entering && t.SoftLineBreak() {
			t.SetSoftLineBreak(false)
			t.SetHardLineBreak(true)
		}
		return ast.WalkContinue, nil
	})
}

func blocks(parent ast.Node, src []byte, ls lines, after int, m *mapper) []Block {
	var out []Block
	var details *Block
	var inDetails []Block
	add := func(b Block) {
		if b.From == 0 {
			b.From = ls.nonBlank(after)
			b.To = b.From
		}
		after = b.To + 1
		if details != nil {
			inDetails = append(inDetails, b)
			return
		}
		out = append(out, b)
	}
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		line := m.lineOf(n)
		if m != nil && parent.Kind() == ast.KindDocument {
			m.node(n, cmp.Or(line, ls.nonBlank(after)), len(out), details != nil)
		}
		switch n := n.(type) {
		case *ast.Heading:
			from, to := ls.span(n, src)
			m.begin(n)
			b := Block{Kind: Heading, Level: n.Level, Inlines: inlines(n, src, style{}, m), From: from, To: to}
			b.Src = m.finish(b.Inlines)
			if m != nil {
				b.From, b.To = line, max(line, to)
				if m.heading(&b, n) {
					b.To++
				}
			} else if atx := strings.HasPrefix(strings.TrimSpace(ls.text(from)), "#"); !atx && ls.underline(to+1) {
				b.To++
			}
			add(b)
		case *ast.Paragraph, *ast.TextBlock:
			m.begin(n)
			if in := inlines(n, src, style{}, m); len(in) > 0 {
				from, to := ls.span(n, src)
				add(Block{Kind: Paragraph, Inlines: in, From: from, To: to, Src: m.finish(in)})
			}
		case *ast.List:
			l := Block{Kind: List, Ordered: n.IsOrdered(), Start: n.Start, Loose: !n.IsTight}
			for p := n.Parent(); p != nil && l.Ordered; p = p.Parent() {
				if pl, ok := p.(*ast.List); ok && pl.IsOrdered() {
					l.Nested++
				}
			}
			l.From, l.To = ls.span(n, src)
			itemAfter := max(l.From, after)
			for it := n.FirstChild(); it != nil; it = it.NextSibling() {
				at := m.lineOf(it)
				marks, inside := m.item(it, at)
				item := Item{Marks: marks, Blocks: m.into(inside, func() []Block { return blocks(it, src, ls, itemAfter, m) })}
				item.From, item.To = ls.span(it, src)
				if at > 0 {
					item.From, item.To = at, max(at, item.To)
				}
				if item.From == 0 {
					item.From = ls.nonBlank(itemAfter)
					item.To = item.From
				}
				for _, b := range item.Blocks {
					item.To = max(item.To, b.To)
				}
				itemAfter = item.To + 1
				l.From = cmp.Or(l.From, item.From)
				if m != nil {
					l.From = min(l.From, item.From)
				}
				l.To = max(l.To, item.To)
				if first := it.FirstChild(); first != nil {
					if box, ok := first.FirstChild().(*east.TaskCheckBox); ok {
						checked := box.IsChecked
						item.Task = &checked
					}
				}
				l.Items = append(l.Items, item)
			}
			add(l)
		case *ast.FencedCodeBlock:
			lang := string(n.Language(src))
			kind := Code
			if lang == "suggestion" {
				kind, lang = Suggestion, ""
			}
			from, to, text := ls.fenced(n, src)
			if m != nil {
				from, to, text = m.fenced(n, line)
			}
			add(Block{Kind: kind, Lang: lang, Text: linesOf(n, src), From: from, To: to, TextLine: text})
		case *ast.CodeBlock:
			from, to := ls.span(n, src)
			add(Block{Kind: Code, Text: linesOf(n, src), From: from, To: to, TextLine: from})
		case *ast.Blockquote:
			q := Block{Kind: Quote, Children: m.into(container{quote: true}, func() []Block { return blocks(n, src, ls, after, m) })}
			q.From, q.To = ls.span(n, src)
			if len(q.Children) > 0 {
				q.From = cmp.Or(q.From, q.Children[0].From)
				q.To = max(q.To, q.Children[len(q.Children)-1].To)
			}
			if line > 0 {
				q.From, q.To = line, max(line, q.To)
			}
			m.quote(&q)
			add(q)
		case *ast.ThematicBreak:
			add(Block{Kind: Rule, From: line, To: line})
		case *east.Table:
			t := Block{Kind: Table}
			t.From, _ = ls.span(n, src)
			t.From = cmp.Or(line, t.From)
			if t.From == 0 {
				t.From = ls.nonBlank(after)
			}
			for _, a := range n.Alignments {
				switch a {
				case east.AlignLeft:
					t.Aligns = append(t.Aligns, AlignLeft)
				case east.AlignCenter:
					t.Aligns = append(t.Aligns, AlignCenter)
				case east.AlignRight:
					t.Aligns = append(t.Aligns, AlignRight)
				default:
					t.Aligns = append(t.Aligns, AlignNone)
				}
			}
			var spans []*Span
			bad := false
			for row := n.FirstChild(); row != nil; row = row.NextSibling() {
				var cells []Cell
				for c := row.FirstChild(); c != nil; c = c.NextSibling() {
					m.begin(c)
					cells = append(cells, inlines(c, src, style{}, m))
					if m != nil {
						spans, bad = append(spans, m.spans...), bad || m.bad
					}
				}
				line := t.From
				if len(t.Rows) > 0 {
					line = t.From + 1 + len(t.Rows)
				}
				t.Rows = append(t.Rows, cells)
				t.RowLines = append(t.RowLines, line)
			}
			t.To = t.RowLines[len(t.RowLines)-1]
			if m != nil {
				if len(t.Rows) == 1 {
					t.To++
				}
				m.spans, m.bad = spans, bad
				var text [][]Inline
				for _, row := range t.Rows {
					for _, c := range row {
						text = append(text, c)
					}
				}
				t.Src = m.finish(text...)
			}
			add(t)
		case *ast.HTMLBlock:
			raw := stripComments(linesOf(n, src))
			if n.HasClosure() {
				raw += stripComments(string(n.ClosureLine.Value(src)))
			}
			raw = strings.TrimSpace(raw)
			from, to := ls.span(n, src)
			if n.HasClosure() {
				to = max(to, ls.line(n.ClosureLine.Start))
			}
			switch {
			case raw == "":
			case strings.HasPrefix(raw, "<details") && details == nil:
				details = &Block{Kind: Details, Summary: summaryOf(raw), From: from, To: to}
				inDetails = nil
				after = to + 1
				if strings.Contains(raw, "</details>") {
					out = append(out, *details)
					details = nil
				}
			case strings.HasPrefix(raw, "</details") && details != nil:
				details.Children = inDetails
				details.To = max(details.To, to)
				out = append(out, *details)
				details = nil
				after = to + 1
			default:
				made := htmlBlock(raw, from, to)
				if m != nil {
					eachBlock(made, func(b *Block) { b.HTMLFrom, b.HTMLTo = int32(from), int32(to) })
				}
				for _, b := range made {
					add(b)
				}
			}
		}
	}
	if details != nil {
		details.Children = inDetails
		for _, b := range inDetails {
			details.To = max(details.To, b.To)
		}
		out = append(out, *details)
	}
	return out
}

type lines struct {
	src    []byte
	starts []int
}

func newLines(src []byte) lines {
	starts := []int{0}
	for i, c := range src {
		if c == '\n' && i+1 < len(src) {
			starts = append(starts, i+1)
		}
	}
	return lines{src: src, starts: starts}
}

func (ls lines) line(off int) int {
	i, found := slices.BinarySearch(ls.starts, off)
	if found {
		return i + 1
	}
	return i
}

func (ls lines) text(n int) string {
	if n < 1 || n > len(ls.starts) {
		return ""
	}
	end := len(ls.src)
	if n < len(ls.starts) {
		end = ls.starts[n]
	}
	return strings.TrimRight(string(ls.src[ls.starts[n-1]:end]), "\r\n")
}

func (ls lines) nonBlank(n int) int {
	for i := max(n, 1); i <= len(ls.starts); i++ {
		if strings.TrimSpace(ls.text(i)) != "" {
			return i
		}
	}
	return max(n, 1)
}

func (ls lines) underline(n int) bool {
	t := strings.TrimSpace(ls.text(n))
	return t != "" && (strings.Trim(t, "=") == "" || strings.Trim(t, "-") == "")
}

func (ls lines) span(n ast.Node, src []byte) (from, to int) {
	lo, hi := -1, -1
	var walk func(n ast.Node)
	walk = func(n ast.Node) {
		if n.Type() == ast.TypeBlock {
			l := n.Lines()
			for i := range l.Len() {
				seg := l.At(i)
				if lo < 0 || seg.Start < lo {
					lo = seg.Start
				}
				hi = max(hi, max(seg.Stop-1, seg.Start))
			}
		}
		if t, ok := n.(*ast.Text); ok {
			if lo < 0 || t.Segment.Start < lo {
				lo = t.Segment.Start
			}
			hi = max(hi, max(t.Segment.Stop-1, t.Segment.Start))
		}
		for c := n.FirstChild(); c != nil; c = c.NextSibling() {
			walk(c)
		}
	}
	walk(n)
	if lo < 0 {
		return 0, 0
	}
	return ls.line(lo), ls.line(hi)
}

func (ls lines) fenced(n *ast.FencedCodeBlock, src []byte) (from, to, text int) {
	l := n.Lines()
	if l.Len() > 0 {
		text = ls.line(l.At(0).Start)
		from = text - 1
		to = ls.line(max(l.At(l.Len()-1).Stop-1, l.At(l.Len()-1).Start)) + 1
	}
	if n.Info != nil {
		from = ls.line(n.Info.Segment.Start)
	}
	if l.Len() == 0 {
		if from == 0 {
			return 0, 0, 0
		}
		text, to = from+1, from+1
	}
	if f := strings.TrimSpace(ls.text(to)); !strings.HasPrefix(f, "```") && !strings.HasPrefix(f, "~~~") {
		to--
	}
	return max(from, 1), max(to, from, 1), text
}

var (
	commentRE = regexp.MustCompile(`(?s)<!--.*?-->`)
	summaryRE = regexp.MustCompile(`(?s)<summary>(.*?)</summary>`)
	refRE     = regexp.MustCompile(`(^|[^\w/])(#\d+|@[A-Za-z0-9][A-Za-z0-9-]*)`)
	tagRE     = regexp.MustCompile(`<[^>]+>`)
)

func stripComments(s string) string { return commentRE.ReplaceAllString(s, "") }

func summaryOf(raw string) string {
	if m := summaryRE.FindStringSubmatch(raw); m != nil {
		return strings.TrimSpace(html.UnescapeString(tagRE.ReplaceAllString(m[1], "")))
	}
	return "Details"
}

func linesOf(n ast.Node, src []byte) string {
	var b strings.Builder
	lines := n.Lines()
	for i := range lines.Len() {
		seg := lines.At(i)
		b.Write(seg.Value(src))
	}
	return strings.TrimRight(b.String(), "\n")
}

type style struct {
	bold, italic, strike, code bool
	link                       string
	image                      bool
	alt                        string
	spans                      []*Span
}

func inlines(parent ast.Node, src []byte, st style, m *mapper) []Inline {
	var out []Inline
	var tags []openTag
	base := st
	emit := func(s string, st style, from *Source) {
		if s == "" {
			return
		}
		in := Inline{Text: s, Bold: st.bold, Italic: st.italic, Strike: st.strike, Code: st.code, Link: st.link, Image: st.image, Alt: st.alt, Src: from}
		if n := len(out); n > 0 && sameStyle(out[n-1], in) {
			join(&out[n-1], in)
			return
		}
		out = append(out, in)
	}
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		switch n := n.(type) {
		case *ast.Text:
			if m != nil {
				s, from := m.text(n, st)
				emit(s, st, from)
			} else {
				emit(unescape(n.Segment.Value(src)), st, nil)
			}
			switch {
			case n.HardLineBreak():
				emit("\n", st, m.lineBreak("\n", st))
			case n.SoftLineBreak() && endsLine(out):
				m.skipBreak()
			case n.SoftLineBreak():
				emit(" ", st, m.lineBreak(" ", st))
			}
		case *ast.String:
			var from *Source
			if m != nil {
				from = m.piece(string(n.Value), m.cur, m.cur, st)
			}
			emit(string(n.Value), st, from)
		case *ast.Emphasis:
			sp, s, mark := m.openDelims(n, st)
			if n.Level >= 2 {
				s.bold = true
			} else {
				s.italic = true
			}
			out = appendMerged(out, inlines(n, src, s, m))
			m.close(sp, mark)
		case *east.Strikethrough:
			sp, s, mark := m.openDelims(n, st)
			s.strike = true
			out = appendMerged(out, inlines(n, src, s, m))
			m.close(sp, mark)
		case *ast.CodeSpan:
			s := st
			s.code = true
			var b strings.Builder
			var segs []text.Segment
			for c := n.FirstChild(); c != nil; c = c.NextSibling() {
				if t, ok := c.(*ast.Text); ok {
					b.Write(t.Segment.Value(src))
					if m != nil {
						segs = append(segs, t.Segment)
					}
				}
			}
			var from *Source
			if m != nil {
				from = m.codeSpan(segs, st)
			}
			emit(b.String(), s, from)
		case *ast.Link:
			sp, s := m.open(SpanLink, "[", st)
			s.link = string(n.Destination)
			out = appendMerged(out, inlines(n, src, s, m))
			m.closeLink(sp, n.Reference)
		case *ast.AutoLink:
			s := st
			s.link = string(n.URL(src))
			label := string(n.Label(src))
			var from *Source
			if m != nil {
				from = m.autoLink(label, st)
			}
			emit(label, s, from)
		case *ast.Image:
			at, s := m.image(st)
			s.link = string(n.Destination)
			alt := strings.TrimSpace(plainInlines(m.quietly(func() []Inline { return inlines(n, src, style{}, m) })))
			s.image, s.alt = true, alt
			drawn := "🖼 " + alt + " ↗"
			emit(drawn, s, m.closeImage(at, n, drawn, s))
		case *ast.RawHTML:
			var b strings.Builder
			for i := range n.Segments.Len() {
				seg := n.Segments.At(i)
				b.Write(seg.Value(src))
			}
			written := b.String()
			raw := stripComments(written)
			tag, known := htmlTag(raw)
			switch {
			case !known && raw == "":
				m.tag(SpanComment, n, st)
			case !known:
				emit(raw, st, m.unknownTag(n, raw, raw == written, st))
			case tag.tag == "br":
				emit("\n", st, m.tagPiece(SpanHTML, n, "\n", st))
			case tag.tag == "img":
				r := newRun()
				htmlReader{last: 1}.image(tag, st, r)
				from := m.tagPiece(SpanImage, n, plainInlines(r.out), st)
				if len(r.out) == 1 {
					r.out[0].Src = from
				}
				out = appendMerged(out, r.out)
			case strings.HasPrefix(raw, "</"):
				tags, st = m.closeTag(tag.tag, tags, n, st)
				st = closed(tag.tag, st, base)
			default:
				sp, s := m.tag(SpanHTML, n, st)
				if sp != nil && !htmlVoid[tag.tag] {
					tags = append(tags, openTag{tag.tag, sp})
					st = s
				}
				st = styled(tag, st)
			}
		case *east.TaskCheckBox:
			m.skipTask()
		default:
			out = appendMerged(out, inlines(n, src, st, m))
		}
	}
	m.endTags(tags)
	return references(trimSpaces(out))
}

func endsLine(out []Inline) bool {
	return len(out) > 0 && strings.HasSuffix(out[len(out)-1].Text, "\n")
}

func sameStyle(a, b Inline) bool {
	a.Text, b.Text = "", ""
	a.Src, b.Src = nil, nil
	return a == b
}

func appendMerged(out, more []Inline) []Inline {
	for _, in := range more {
		if n := len(out); n > 0 && sameStyle(out[n-1], in) {
			join(&out[n-1], in)
			continue
		}
		out = append(out, in)
	}
	return out
}

func trimSpaces(in []Inline) []Inline {
	if len(in) == 0 {
		return in
	}
	first, last := &in[0], &in[len(in)-1]
	*first = cut(*first, len(first.Text)-len(strings.TrimLeft(first.Text, " ")), len(first.Text))
	*last = cut(*last, 0, len(strings.TrimRight(last.Text, " ")))
	out := in[:0]
	for _, x := range in {
		if x.Text != "" {
			out = append(out, x)
		}
	}
	return out
}

func references(in []Inline) []Inline {
	var out []Inline
	for _, x := range in {
		if x.Link != "" || x.Code || x.Image && x.Src != nil {
			out = append(out, x)
			continue
		}
		from := 0
		for {
			ref := refRE.FindStringSubmatchIndex(x.Text[from:])
			if ref == nil {
				break
			}
			start, end := from+ref[4], from+ref[5]
			if start > from {
				out = append(out, cut(x, from, start))
			}
			y := cut(x, start, end)
			y.Link = y.Text
			out = append(out, y)
			from = end
		}
		if from < len(x.Text) {
			out = append(out, cut(x, from, len(x.Text)))
		}
	}
	return out
}

func plainInlines(in []Inline) string {
	var b strings.Builder
	for _, x := range in {
		b.WriteString(x.Text)
	}
	return b.String()
}

func Plain(doc []Block) string {
	var lines []string
	var walk func([]Block)
	walk = func(bs []Block) {
		for _, b := range bs {
			switch b.Kind {
			case Paragraph, Heading:
				lines = append(lines, plainInlines(b.Inlines))
			case Code, Suggestion:
				lines = append(lines, b.Text)
			case List:
				for _, it := range b.Items {
					walk(it.Blocks)
				}
			case Quote:
				walk(b.Children)
			case Details:
				lines = append(lines, b.Summary)
				walk(b.Children)
			case Table:
				for _, r := range b.Rows {
					var cells []string
					for _, c := range r {
						cells = append(cells, plainInlines(c))
					}
					lines = append(lines, strings.Join(cells, " "))
				}
			}
		}
	}
	walk(doc)
	return strings.Join(lines, "\n")
}

func OrderedMark(nested, n int) string {
	switch nested % 3 {
	case 1:
		if n >= 1 && n <= 26 {
			return string(rune('a'+n-1)) + "."
		}
	case 2:
		if n >= 1 && n < 40 {
			return roman(n) + "."
		}
	}
	return fmt.Sprintf("%d.", n)
}

func roman(n int) string {
	var b strings.Builder
	for _, r := range []struct {
		v int
		s string
	}{{10, "x"}, {9, "ix"}, {5, "v"}, {4, "iv"}, {1, "i"}} {
		for n >= r.v {
			b.WriteString(r.s)
			n -= r.v
		}
	}
	return b.String()
}
