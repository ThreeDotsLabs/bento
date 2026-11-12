package buffer

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

type EditKind int

const (
	KindOther EditKind = iota
	KindTypeWord
	KindTypeSpace
	KindDeleteBack
	KindDeleteForward
)

func (b *Buffer) Edit(edits []Edit, before []Selection, kind EditKind, at time.Time) []Pos {
	if len(edits) == 0 {
		return nil
	}
	for _, e := range edits {
		b.mustValid(e.Range.Start, "Edit")
		b.mustValid(e.Range.End, "Edit")
	}
	ps := place(edits)
	inverse := b.apply(ps)
	forward := make([]Edit, len(ps))
	for i, p := range ps {
		forward[i] = p.e
	}
	b.record(batch{forward: forward, inverse: inverse}, before, kind, at)
	ends := make([]Pos, len(edits))
	for _, p := range ps {
		ends[p.idx] = p.end
	}
	return ends
}

func MapPos(p Pos, edits []Edit, bias Bias) Pos {
	return mapPos(p, place(edits), bias)
}

func InsertedRanges(edits []Edit) []Range {
	out := make([]Range, len(edits))
	for _, p := range place(edits) {
		out[p.idx] = Range{Start: p.start, End: p.end}
	}
	return out
}

type placed struct {
	idx        int
	e          Edit
	start, end Pos
	lineDelta  int
}

func place(edits []Edit) []placed {
	ps := make([]placed, len(edits))
	for i, e := range edits {
		e.Range = Ordered(e.Range.Start, e.Range.End)
		if strings.Contains(e.Text, "\r\n") {
			e.Text = strings.ReplaceAll(e.Text, "\r\n", "\n")
		}
		ps[i] = placed{idx: i, e: e}
	}
	slices.SortStableFunc(ps, func(x, y placed) int {
		switch {
		case x.e.Range.Start.Less(y.e.Range.Start):
			return -1
		case y.e.Range.Start.Less(x.e.Range.Start):
			return 1
		}
		return 0
	})
	delta := 0
	for i := range ps {
		r := ps[i].e.Range
		var start Pos
		if i > 0 {
			prev := ps[i-1]
			if r.Start.Less(prev.e.Range.End) || r.Start == prev.e.Range.Start {
				panic(fmt.Sprintf("buffer: edits overlap: %s and %s", fmtRange(prev.e.Range), fmtRange(r)))
			}
			if r.Start.Line == prev.e.Range.End.Line {
				start = Pos{Line: prev.end.Line, Col: prev.end.Col + r.Start.Col - prev.e.Range.End.Col}
			}
		}
		if i == 0 || r.Start.Line != ps[i-1].e.Range.End.Line {
			start = Pos{Line: r.Start.Line + delta, Col: r.Start.Col}
		}
		delta += strings.Count(ps[i].e.Text, "\n") - (r.End.Line - r.Start.Line)
		ps[i].start = start
		ps[i].end = advance(start, ps[i].e.Text)
		ps[i].lineDelta = delta
	}
	return ps
}

func fmtRange(r Range) string {
	return fmt.Sprintf("%d:%d-%d:%d", r.Start.Line, r.Start.Col, r.End.Line, r.End.Col)
}

func advance(p Pos, text string) Pos {
	nl := strings.LastIndexByte(text, '\n')
	if nl < 0 {
		return Pos{Line: p.Line, Col: p.Col + utf8.RuneCountInString(text)}
	}
	return Pos{Line: p.Line + strings.Count(text, "\n"), Col: utf8.RuneCountInString(text[nl+1:])}
}

func mapPos(p Pos, ps []placed, bias Bias) Pos {
	j := sort.Search(len(ps), func(i int) bool { return p.Less(ps[i].e.Range.Start) })
	if j == 0 {
		return p
	}
	e := ps[j-1]
	switch {
	case p == e.e.Range.Start:
		if bias == Right {
			return e.end
		}
		return e.start
	case p.Less(e.e.Range.End):
		return e.start
	case p.Line == e.e.Range.End.Line:
		return Pos{Line: e.end.Line, Col: e.end.Col + p.Col - e.e.Range.End.Col}
	}
	return Pos{Line: p.Line + e.lineDelta, Col: p.Col}
}

func (b *Buffer) apply(ps []placed) []Edit {
	inverse := make([]Edit, len(ps))
	multiline := 0
	for i, p := range ps {
		inverse[i] = Edit{Range: Range{Start: p.start, End: p.end}, Text: b.slice(p.e.Range)}
		if p.e.Range.Start.Line != p.e.Range.End.Line || strings.Contains(p.e.Text, "\n") {
			multiline++
		}
	}
	if multiline <= 4 {
		for i := len(ps) - 1; i >= 0; i-- {
			b.splice(ps[i].e)
		}
	} else {
		b.rebuild(ps)
	}
	for id, a := range b.anchors {
		a.pos = mapPos(a.pos, ps, a.bias)
		b.anchors[id] = a
	}
	b.version++
	return inverse
}

func (b *Buffer) splice(e Edit) {
	s, t := e.Range.Start, e.Range.End
	first, last := b.lines[s.Line], b.lines[t.Line]
	prefix := first[:byteCol(first, s.Col)]
	suffix := last[byteCol(last, t.Col):]
	if s.Line == t.Line && !strings.Contains(e.Text, "\n") {
		b.lines[s.Line] = prefix + e.Text + suffix
		return
	}
	parts := strings.Split(e.Text, "\n")
	parts[0] = prefix + parts[0]
	parts[len(parts)-1] += suffix
	b.lines = slices.Replace(b.lines, s.Line, t.Line+1, parts...)
}

func (b *Buffer) rebuild(ps []placed) {
	out := make([]string, 0, len(b.lines)+ps[len(ps)-1].lineDelta)
	var cur strings.Builder
	from := Pos{}
	copyOld := func(to Pos) {
		line := b.lines[from.Line]
		if from.Line == to.Line {
			cur.WriteString(line[byteCol(line, from.Col):byteCol(line, to.Col)])
			return
		}
		cur.WriteString(line[byteCol(line, from.Col):])
		out = append(out, cur.String())
		cur.Reset()
		out = append(out, b.lines[from.Line+1:to.Line]...)
		last := b.lines[to.Line]
		cur.WriteString(last[:byteCol(last, to.Col)])
	}
	for _, p := range ps {
		copyOld(p.e.Range.Start)
		parts := strings.Split(p.e.Text, "\n")
		cur.WriteString(parts[0])
		for _, part := range parts[1:] {
			out = append(out, cur.String())
			cur.Reset()
			cur.WriteString(part)
		}
		from = p.e.Range.End
	}
	copyOld(b.EndPos())
	b.lines = append(out, cur.String())
}
