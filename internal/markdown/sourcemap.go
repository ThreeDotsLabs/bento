package markdown

import (
	"slices"
	"unicode/utf8"

	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
)

type Source struct {
	Pieces []Piece
}

type Piece struct {
	At, Len int
	Range   buffer.Range
	Atomic  bool
	Spans   []*Span
}

type SpanKind int

const (
	SpanBold SpanKind = iota
	SpanItalic
	SpanStrike
	SpanCode
	SpanLink
	SpanURL
	SpanImage
	SpanHTML
	SpanComment
)

type Span struct {
	Kind        SpanKind
	Open, Close buffer.Range
	Ref         bool
}

func (s *Span) Range() buffer.Range {
	return buffer.Range{Start: s.Open.Start, End: s.Close.End}
}

type MarkKind int

const (
	MarkHeading MarkKind = iota
	MarkHeadingEnd
	MarkUnderline
	MarkItem
	MarkTask
	MarkQuote
)

type Mark struct {
	Kind  MarkKind
	Range buffer.Range
}

type BlockSource struct {
	Marks []Mark
	Spans []*Span
}

func PosAt(text []Inline, at int, bias buffer.Bias) (pos buffer.Pos, ok bool) {
	base := 0
	for _, in := range text {
		if in.Src != nil {
			for _, p := range in.Src.Pieces {
				from, to := base+p.At, base+p.At+p.Len
				if at < from {
					return pos, ok
				}
				if at > to || at == from && ok && bias == buffer.Left {
					continue
				}
				switch {
				case at == from:
					pos = p.Range.Start
				case at == to || p.Atomic:
					pos = p.Range.End
				default:
					pos = p.Range.Start
					pos.Col += at - from
				}
				ok = true
			}
		}
		base += in.runes()
	}
	return pos, ok
}

func (x Inline) runes() int {
	if x.Src != nil && len(x.Src.Pieces) > 0 {
		last := x.Src.Pieces[len(x.Src.Pieces)-1]
		return last.At + last.Len
	}
	return utf8.RuneCountInString(x.Text)
}

func RuneAt(text []Inline, pos buffer.Pos) (at int, exact bool) {
	base := 0
	for _, in := range text {
		if in.Src != nil {
			for _, p := range in.Src.Pieces {
				switch {
				case pos.Less(p.Range.Start):
					return at, false
				case pos == p.Range.Start:
					return base + p.At, true
				case pos == p.Range.End:
					return base + p.At + p.Len, true
				case pos.Less(p.Range.End):
					if p.Atomic {
						return base + p.At, false
					}
					return base + p.At + pos.Col - p.Range.Start.Col, true
				}
				at = base + p.At + p.Len
			}
		}
		base += in.runes()
	}
	return at, false
}

func join(a *Inline, b Inline) {
	if a.Src != nil && b.Src != nil {
		by := utf8.RuneCountInString(a.Text)
		for _, p := range b.Src.Pieces {
			p.At += by
			a.Src.add(p)
		}
	}
	a.Text += b.Text
}

func (s *Source) add(p Piece) {
	if n := len(s.Pieces); n > 0 {
		last := &s.Pieces[n-1]
		if !last.Atomic && !p.Atomic && last.Range.End == p.Range.Start && slices.Equal(last.Spans, p.Spans) {
			last.Range.End = p.Range.End
			last.Len += p.Len
			return
		}
	}
	s.Pieces = append(s.Pieces, p)
}

func cut(x Inline, from, to int) Inline {
	if from == 0 && to == len(x.Text) {
		return x
	}
	whole := x
	x.Text = whole.Text[from:to]
	if whole.Src == nil {
		return x
	}
	first := utf8.RuneCountInString(whole.Text[:from])
	last := first + utf8.RuneCountInString(x.Text)
	x.Src = &Source{}
	for _, p := range whole.Src.Pieces {
		lo, hi := max(p.At, first), min(p.At+p.Len, last)
		if lo >= hi {
			continue
		}
		if p.Atomic {
			if lo > p.At {
				p.Range.Start = p.Range.End
			}
		} else {
			p.Range.End.Col = p.Range.Start.Col + hi - p.At
			p.Range.Start.Col += lo - p.At
		}
		p.At, p.Len = lo-first, hi-lo
		x.Src.add(p)
	}
	return x
}
