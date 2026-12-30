package markdown

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"

	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
)

type Doc struct {
	Blocks []Block
	Parts  []Part

	refs []parser.Reference
}

type Part struct {
	From, To   int
	First, End int
	Refs       bool

	file string
}

func ParseDoc(src string) Doc { return parseDoc([]byte(src), true, nil, "") }

func parseDoc(src []byte, top bool, refs []parser.Reference, named string) Doc {
	if !utf8.Valid(src) {
		src = []byte(string([]rune(string(src))))
	}
	body := src
	var d Doc
	after := 1
	if top {
		var front *Block
		if front, body = cutFrontMatter(src); front != nil {
			d.Blocks = append(d.Blocks, *front)
			d.Parts = append(d.Parts, Part{From: 1, To: front.To, End: 1})
			after = front.To + 1
		}
	}
	ctx := parser.NewContext()
	for _, r := range refs {
		ctx.AddReference(r)
	}
	tree := md.Parser().Parse(text.NewReader(body), parser.WithContext(ctx))
	d.refs = ctx.References()
	ls := newLines(body)
	m := newMapper(body, ls)
	base := len(d.Blocks)
	d.Blocks = append(d.Blocks, blocks(tree, body, ls, after, m)...)
	line := after - 1
	for _, n := range m.nodes {
		if last := len(d.Parts) - 1; last >= 0 && (n.joined || n.line <= line) {
			d.Parts[last].From = min(d.Parts[last].From, n.line)
		} else {
			d.Parts = append(d.Parts, Part{From: n.line, First: base + n.blocks})
		}
		line = max(line, n.line)
	}
	for i := range d.Parts {
		p := &d.Parts[i]
		last := len(ls.starts)
		p.End = len(d.Blocks)
		if i+1 < len(d.Parts) {
			last, p.End = d.Parts[i+1].From-1, d.Parts[i+1].First
		}
		if p.To == 0 {
			for p.To = last; p.To > p.From && strings.TrimSpace(ls.text(p.To)) == ""; {
				p.To--
			}
		}
		p.file = named
		if own := d.Blocks[p.First:p.End]; len(own) > 0 {
			for _, b := range own {
				p.To = max(p.To, b.To)
			}
			p.Refs = refersOut(own)
			named = markPaths(own, named)
		}
	}
	return d
}

func refersOut(doc []Block) bool {
	found := false
	eachBlock(doc, func(b *Block) {
		if b.Src != nil {
			found = found || slices.ContainsFunc(b.Src.Spans, func(s *Span) bool { return s.Ref })
		}
	})
	return found
}

func eachBlock(doc []Block, fn func(*Block)) {
	for i := range doc {
		b := &doc[i]
		fn(b)
		eachBlock(b.Children, fn)
		for j := range b.Items {
			eachBlock(b.Items[j].Blocks, fn)
		}
	}
}

func shift(doc []Block, by int) {
	if by == 0 {
		return
	}
	shiftText := func(in []Inline) {
		for _, x := range in {
			if x.Src != nil {
				for i := range x.Src.Pieces {
					shiftRange(&x.Src.Pieces[i].Range, by)
				}
			}
		}
	}
	shiftMarks := func(marks []Mark) {
		for i := range marks {
			shiftRange(&marks[i].Range, by)
		}
	}
	eachBlock(doc, func(b *Block) {
		b.From += by
		b.To += by
		if b.TextLine > 0 {
			b.TextLine += by
		}
		if b.HTMLFrom > 0 {
			b.HTMLFrom, b.HTMLTo = b.HTMLFrom+int32(by), b.HTMLTo+int32(by)
		}
		for i := range b.RowLines {
			b.RowLines[i] += by
		}
		shiftText(b.Inlines)
		for _, row := range b.Rows {
			for _, c := range row {
				shiftText(c)
			}
		}
		for i := range b.Items {
			b.Items[i].From += by
			b.Items[i].To += by
			shiftMarks(b.Items[i].Marks)
		}
		if b.Src == nil {
			return
		}
		shiftMarks(b.Src.Marks)
		for _, s := range b.Src.Spans {
			shiftRange(&s.Open, by)
			shiftRange(&s.Close, by)
		}
	})
}

func shiftRange(r *buffer.Range, by int) {
	r.Start.Line += by
	r.End.Line += by
}
