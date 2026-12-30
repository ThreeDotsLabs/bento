package codeview

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/markdown"
)

func (v *EditorPane) copyPlain(u *CodeView, st *EditorState) {
	if st.Buf == nil {
		return
	}
	var rows []MdRow
	if l := st.live; st.liveOn() {
		if l.ready(); l.dirty {
			l.clean()
			l.show()
		}
		rows = l.base
	} else {
		rows = MdRowsOf(markdown.ParseDoc(st.Buf.Text()).Blocks)
	}
	var parts []string
	for _, s := range st.Sels {
		r, end := s.Range(), ""
		if r.Empty() {
			line := s.Head.Line
			r, end = buffer.Range{Start: buffer.Pos{Line: line}, End: buffer.Pos{Line: line, Col: st.Buf.LineLen(line)}}, "\n"
		}
		parts = append(parts, plainOfRange(st.Buf, rows, r)+end)
	}
	if text := strings.Join(parts, "\n"); text != "" {
		u.SetPendingCopy(text)
	}
}

func plainOfRange(buf *buffer.Buffer, rows []MdRow, r buffer.Range) string {
	var on []MdRow
	for _, row := range rows {
		if row.from <= r.End.Line+1 && r.Start.Line+1 <= row.to {
			if row, ok := asRendered(row); ok {
				on = append(on, row)
			}
		}
	}
	var a, b mdTextPos
	starts, ends := false, false
	for i := range on {
		for k, p := range rowSources(on[i]) {
			first, ok := p.start()
			if !ok {
				continue
			}
			from, to := p.within(buf, r)
			if in := !r.Start.Less(first) && r.Start.Line < p.to; in || !starts {
				a, starts = mdTextPos{i, k, from}, true
			}
			if !r.End.Less(first) {
				b, ends = mdTextPos{i, k, to}, true
			}
		}
	}
	if !ends || b.before(a) {
		return ""
	}
	return mdTextBetween(on, a, b)
}

func asRendered(r MdRow) (MdRow, bool) {
	if _, ok := liveMark(r.Block); ok {
		return r, false
	}
	var drawn func(bs []markdown.Block) []markdown.Block
	drawn = func(bs []markdown.Block) []markdown.Block {
		out := make([]markdown.Block, 0, len(bs))
		for _, b := range bs {
			if _, ok := liveMark(b); ok {
				continue
			}
			b.Children = drawn(b.Children)
			b.Items = slices.Clone(b.Items)
			for i := range b.Items {
				b.Items[i].Blocks = drawn(b.Items[i].Blocks)
			}
			out = append(out, b)
		}
		return out
	}
	switch r.Kind {
	case MdRowItem:
		r.own = drawn(r.own)
	case MdRowBlock:
		r.Block = drawn([]markdown.Block{r.Block})[0]
	}
	return r, true
}

type mdPartSource struct {
	in       []markdown.Inline
	code     string
	isCode   bool
	cell     bool
	from, to int
}

func rowSources(r MdRow) []mdPartSource {
	switch r.Kind {
	case MdRowTable:
		var out []mdPartSource
		for _, cell := range r.Block.Rows[r.index] {
			out = append(out, mdPartSource{in: cell, cell: true, from: r.from, to: r.to})
		}
		return out
	case MdRowItem:
		var out []mdPartSource
		for _, b := range r.own {
			out = append(out, blockSources(b)...)
		}
		return out
	case MdRowCode:
		return []mdPartSource{{code: MdCodeLine(r), isCode: true, from: r.from, to: r.to}}
	}
	return blockSources(r.Block)
}

func blockSources(b markdown.Block) []mdPartSource {
	var out []mdPartSource
	switch b.Kind {
	case markdown.Heading, markdown.Paragraph:
		from, to := liveExtent(b)
		out = append(out, mdPartSource{in: b.Inlines, from: from, to: to})
	case markdown.Code:
		if isDiagram(b.Lang) {
			return nil
		}
		for i, line := range strings.Split(b.Text, "\n") {
			p := mdPartSource{code: line, isCode: true, from: b.TextLine + i, to: b.TextLine + i}
			if b.TextLine == 0 {
				p.from, p.to = liveExtent(b)
			}
			out = append(out, p)
		}
	case markdown.Quote:
		for _, c := range b.Children {
			out = append(out, blockSources(c)...)
		}
	case markdown.List:
		for _, it := range b.Items {
			for _, c := range it.Blocks {
				out = append(out, blockSources(c)...)
			}
		}
	}
	return out
}

func (p mdPartSource) start() (at buffer.Pos, ok bool) {
	if !p.cell {
		return buffer.Pos{Line: p.from - 1}, true
	}
	for _, in := range p.in {
		if in.Src != nil && len(in.Src.Pieces) > 0 {
			return in.Src.Pieces[0].Range.Start, true
		}
	}
	return at, false
}

func (p mdPartSource) within(buf *buffer.Buffer, r buffer.Range) (from, to int) {
	runes, mapped := 0, true
	for _, in := range p.in {
		runes += utf8.RuneCountInString(in.Text)
		mapped = mapped && in.Src != nil
	}
	switch {
	case p.isCode && p.from == p.to:
		return p.codeBefore(buf, r.Start), p.codeBefore(buf, r.End)
	case p.isCode:
		runes, mapped = utf8.RuneCountInString(mdExpandTabs(p.code)), false
	}
	if mapped {
		return p.before(r.Start), p.before(r.End)
	}
	first := buffer.Pos{Line: p.from - 1}
	last := buffer.Pos{Line: min(p.to, buf.LineCount()) - 1}
	last.Col = buf.LineLen(last.Line)
	if first.Less(r.End) && r.Start.Less(last) {
		return 0, runes
	}
	return 0, 0
}

func (p mdPartSource) before(at buffer.Pos) int {
	n, base := 0, 0
	for _, in := range p.in {
		for _, piece := range in.Src.Pieces {
			switch {
			case !at.Less(piece.Range.End):
				n = base + piece.At + piece.Len
			case piece.Range.Start.Less(at) && !piece.Atomic:
				n = base + piece.At + at.Col - piece.Range.Start.Col
			}
		}
		base += utf8.RuneCountInString(in.Text)
	}
	return n
}

func (p mdPartSource) codeBefore(buf *buffer.Buffer, at buffer.Pos) int {
	text := []rune(p.code)
	n := 0
	switch {
	case at.Line+1 > p.from:
		n = len(text)
	case at.Line+1 == p.from:
		written := buf.Line(at.Line)
		lead := 0
		if strings.HasSuffix(written, p.code) {
			lead = utf8.RuneCountInString(written) - len(text)
		}
		n = min(max(at.Col-lead, 0), len(text))
	}
	return utf8.RuneCountInString(mdExpandTabs(string(text[:n])))
}
