package buffer

type Pos struct {
	Line int
	Col  int
}

func (p Pos) Less(q Pos) bool {
	return p.Line < q.Line || (p.Line == q.Line && p.Col < q.Col)
}

type Range struct {
	Start, End Pos
}

func (r Range) Empty() bool { return r.Start == r.End }

func (r Range) Contains(p Pos) bool {
	return !p.Less(r.Start) && p.Less(r.End)
}

func Ordered(a, b Pos) Range {
	if b.Less(a) {
		return Range{Start: b, End: a}
	}
	return Range{Start: a, End: b}
}

type Selection struct {
	Anchor, Head Pos
	Goal         int
}

func (s Selection) Range() Range { return Ordered(s.Anchor, s.Head) }

func Caret(p Pos) Selection { return Selection{Anchor: p, Head: p, Goal: -1} }

type Edit struct {
	Range Range
	Text  string
}

type Bias int

const (
	Left Bias = iota
	Right
)
