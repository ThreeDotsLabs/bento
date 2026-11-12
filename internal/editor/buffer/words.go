package buffer

import "unicode"

type class uint8

const (
	classSpace class = iota
	classWord
	classPunct
)

func classes(rs []rune) []class {
	out := make([]class, len(rs))
	for i, r := range rs {
		switch {
		case i > 0 && joins(r):
			out[i] = out[i-1]
		case unicode.IsSpace(r):
			out[i] = classSpace
		case r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r):
			out[i] = classWord
		default:
			out[i] = classPunct
		}
	}
	return out
}

func joins(r rune) bool {
	return unicode.IsMark(r) || r == 0x200D || (r >= 0x1F3FB && r <= 0x1F3FF) || (r >= 0xFE00 && r <= 0xFE0F)
}

func (b *Buffer) lineClasses(line int) []class {
	return classes([]rune(b.lines[line]))
}

func (b *Buffer) WordAt(p Pos) Range {
	p = b.ClampPos(p)
	cs := b.lineClasses(p.Line)
	pick := func(i int) Range {
		c := cs[i]
		s, e := i, i+1
		for s > 0 && cs[s-1] == c {
			s--
		}
		for e < len(cs) && cs[e] == c {
			e++
		}
		return Range{Start: Pos{Line: p.Line, Col: s}, End: Pos{Line: p.Line, Col: e}}
	}
	for _, want := range []class{classWord, classPunct, classSpace} {
		if p.Col < len(cs) && cs[p.Col] == want {
			return pick(p.Col)
		}
		if p.Col > 0 && cs[p.Col-1] == want {
			return pick(p.Col - 1)
		}
	}
	return Range{Start: p, End: p}
}

func (b *Buffer) NextWordEnd(p Pos) Pos {
	p = b.ClampPos(p)
	cs := b.lineClasses(p.Line)
	if p.Col >= len(cs) {
		if p.Line+1 < len(b.lines) {
			return Pos{Line: p.Line + 1}
		}
		return p
	}
	i := p.Col
	for i < len(cs) && cs[i] == classSpace {
		i++
	}
	if i < len(cs) {
		c := cs[i]
		for i < len(cs) && cs[i] == c {
			i++
		}
	}
	return Pos{Line: p.Line, Col: i}
}

func (b *Buffer) NextWordStart(p Pos) Pos {
	p = b.ClampPos(p)
	cs := b.lineClasses(p.Line)
	if p.Col >= len(cs) {
		if p.Line+1 >= len(b.lines) {
			return p
		}
		next := b.lineClasses(p.Line + 1)
		i := 0
		for i < len(next) && next[i] == classSpace {
			i++
		}
		return Pos{Line: p.Line + 1, Col: i}
	}
	i := p.Col
	if c := cs[i]; c != classSpace {
		for i < len(cs) && cs[i] == c {
			i++
		}
	}
	for i < len(cs) && cs[i] == classSpace {
		i++
	}
	return Pos{Line: p.Line, Col: i}
}

func (b *Buffer) PrevWordStart(p Pos) Pos {
	p = b.ClampPos(p)
	if p.Col == 0 {
		if p.Line > 0 {
			return Pos{Line: p.Line - 1, Col: b.LineLen(p.Line - 1)}
		}
		return p
	}
	cs := b.lineClasses(p.Line)
	i := p.Col
	for i > 0 && cs[i-1] == classSpace {
		i--
	}
	if i > 0 {
		c := cs[i-1]
		for i > 0 && cs[i-1] == c {
			i--
		}
	}
	return Pos{Line: p.Line, Col: i}
}
