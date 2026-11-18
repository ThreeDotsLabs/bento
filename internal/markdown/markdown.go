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
	Ordered            bool
	Start              int
	Loose              bool
	Nested             int
	Items              []Item
	Children           []Block
	Summary            string
	Rows               [][]Cell
	RowLines           []int
	Aligns             []Align
	Front              bool
	From, To, TextLine int
}

type Item struct {
	Task     *bool
	Blocks   []Block
	From, To int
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
}

var md = goldmark.New(goldmark.WithExtensions(extension.GFM))

func Parse(src string) []Block { return parse([]byte(src), true) }

func parse(src []byte, comment bool) []Block {
	doc := md.Parser().Parse(text.NewReader(src))
	if comment {
		breakLines(doc)
	}
	out := blocks(doc, src, newLines(src), 1)
	markPaths(out)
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

func blocks(parent ast.Node, src []byte, ls lines, after int) []Block {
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
		switch n := n.(type) {
		case *ast.Heading:
			from, to := ls.span(n, src)
			if atx := strings.HasPrefix(strings.TrimSpace(ls.text(from)), "#"); !atx && ls.underline(to+1) {
				to++
			}
			add(Block{Kind: Heading, Level: n.Level, Inlines: inlines(n, src, style{}), From: from, To: to})
		case *ast.Paragraph, *ast.TextBlock:
			if in := inlines(n, src, style{}); len(in) > 0 {
				from, to := ls.span(n, src)
				add(Block{Kind: Paragraph, Inlines: in, From: from, To: to})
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
				item := Item{Blocks: blocks(it, src, ls, itemAfter)}
				item.From, item.To = ls.span(it, src)
				if item.From == 0 {
					item.From = ls.nonBlank(itemAfter)
					item.To = item.From
				}
				for _, b := range item.Blocks {
					item.To = max(item.To, b.To)
				}
				itemAfter = item.To + 1
				l.From = cmp.Or(l.From, item.From)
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
			add(Block{Kind: kind, Lang: lang, Text: linesOf(n, src), From: from, To: to, TextLine: text})
		case *ast.CodeBlock:
			from, to := ls.span(n, src)
			add(Block{Kind: Code, Text: linesOf(n, src), From: from, To: to, TextLine: from})
		case *ast.Blockquote:
			q := Block{Kind: Quote, Children: blocks(n, src, ls, after)}
			q.From, q.To = ls.span(n, src)
			if len(q.Children) > 0 {
				q.From = cmp.Or(q.From, q.Children[0].From)
				q.To = max(q.To, q.Children[len(q.Children)-1].To)
			}
			add(q)
		case *ast.ThematicBreak:
			add(Block{Kind: Rule})
		case *east.Table:
			t := Block{Kind: Table}
			t.From, _ = ls.span(n, src)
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
			for row := n.FirstChild(); row != nil; row = row.NextSibling() {
				var cells []Cell
				for c := row.FirstChild(); c != nil; c = c.NextSibling() {
					cells = append(cells, inlines(c, src, style{}))
				}
				line := t.From
				if len(t.Rows) > 0 {
					line = t.From + 1 + len(t.Rows)
				}
				t.Rows = append(t.Rows, cells)
				t.RowLines = append(t.RowLines, line)
			}
			t.To = t.RowLines[len(t.RowLines)-1]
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
				for _, b := range htmlBlock(raw, from, to) {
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
		return strings.TrimSpace(tagRE.ReplaceAllString(m[1], ""))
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
}

func inlines(parent ast.Node, src []byte, st style) []Inline {
	var out []Inline
	base := st
	emit := func(s string, st style) {
		if s == "" {
			return
		}
		in := Inline{Text: s, Bold: st.bold, Italic: st.italic, Strike: st.strike, Code: st.code, Link: st.link, Image: st.image, Alt: st.alt}
		if n := len(out); n > 0 && sameStyle(out[n-1], in) {
			out[n-1].Text += s
			return
		}
		out = append(out, in)
	}
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		switch n := n.(type) {
		case *ast.Text:
			emit(string(n.Segment.Value(src)), st)
			switch {
			case n.HardLineBreak():
				emit("\n", st)
			case n.SoftLineBreak() && !endsLine(out):
				emit(" ", st)
			}
		case *ast.String:
			emit(string(n.Value), st)
		case *ast.Emphasis:
			s := st
			if n.Level >= 2 {
				s.bold = true
			} else {
				s.italic = true
			}
			out = appendMerged(out, inlines(n, src, s))
		case *east.Strikethrough:
			s := st
			s.strike = true
			out = appendMerged(out, inlines(n, src, s))
		case *ast.CodeSpan:
			s := st
			s.code = true
			var b strings.Builder
			for c := n.FirstChild(); c != nil; c = c.NextSibling() {
				if t, ok := c.(*ast.Text); ok {
					b.Write(t.Segment.Value(src))
				}
			}
			emit(b.String(), s)
		case *ast.Link:
			s := st
			s.link = string(n.Destination)
			out = appendMerged(out, inlines(n, src, s))
		case *ast.AutoLink:
			s := st
			s.link = string(n.URL(src))
			emit(string(n.Label(src)), s)
		case *ast.Image:
			s := st
			s.link = string(n.Destination)
			alt := strings.TrimSpace(plainInlines(inlines(n, src, style{})))
			s.image, s.alt = true, alt
			emit("🖼 "+alt+" ↗", s)
		case *ast.RawHTML:
			var b strings.Builder
			for i := range n.Segments.Len() {
				seg := n.Segments.At(i)
				b.Write(seg.Value(src))
			}
			raw := stripComments(b.String())
			tag, known := htmlTag(raw)
			switch {
			case !known:
				emit(raw, st)
			case tag.tag == "br":
				emit("\n", st)
			case tag.tag == "img":
				r := newRun()
				htmlReader{last: 1}.image(tag, st, r)
				out = appendMerged(out, r.out)
			case strings.HasPrefix(raw, "</"):
				st = closed(tag.tag, st, base)
			default:
				st = styled(tag, st)
			}
		case *east.TaskCheckBox:
		default:
			out = appendMerged(out, inlines(n, src, st))
		}
	}
	return references(trimSpaces(out))
}

func endsLine(out []Inline) bool {
	return len(out) > 0 && strings.HasSuffix(out[len(out)-1].Text, "\n")
}

func sameStyle(a, b Inline) bool {
	a.Text, b.Text = "", ""
	return a == b
}

func appendMerged(out, more []Inline) []Inline {
	for _, in := range more {
		if n := len(out); n > 0 && sameStyle(out[n-1], in) {
			out[n-1].Text += in.Text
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
	in[0].Text = strings.TrimLeft(in[0].Text, " ")
	in[len(in)-1].Text = strings.TrimRight(in[len(in)-1].Text, " ")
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
		if x.Link != "" || x.Code {
			out = append(out, x)
			continue
		}
		rest := x.Text
		for {
			m := refRE.FindStringSubmatchIndex(rest)
			if m == nil {
				break
			}
			start, end := m[4], m[5]
			if start > 0 {
				y := x
				y.Text = rest[:start]
				out = append(out, y)
			}
			y := x
			y.Text, y.Link = rest[start:end], rest[start:end]
			out = append(out, y)
			rest = rest[end:]
		}
		if rest != "" {
			y := x
			y.Text = rest
			out = append(out, y)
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
