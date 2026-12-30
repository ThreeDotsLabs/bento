package buffer

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

type Buffer struct {
	lines   []string
	crlf    bool
	version uint64

	undo, redo        []*txn
	merge             bool
	grouping, grouped bool
	lastTxn           uint64
	savedAt           uint64
	saved             []string

	anchors    map[AnchorID]anchor
	nextAnchor AnchorID
}

func New(text string) *Buffer {
	b := &Buffer{anchors: map[AnchorID]anchor{}}
	b.lines, b.crlf = splitLines(text)
	b.saved = slices.Clone(b.lines)
	return b
}

func splitLines(text string) ([]string, bool) {
	i := strings.IndexByte(text, '\n')
	crlf := i > 0 && text[i-1] == '\r'
	lines := strings.Split(text, "\n")
	if crlf {
		for i := 0; i < len(lines)-1; i++ {
			lines[i] = strings.TrimSuffix(lines[i], "\r")
		}
	}
	return lines, crlf
}

func (b *Buffer) LineCount() int { return len(b.lines) }

func (b *Buffer) Line(i int) string { return b.lines[i] }

func (b *Buffer) LineLen(i int) int { return utf8.RuneCountInString(b.lines[i]) }

func (b *Buffer) CRLF() bool { return b.crlf }

func (b *Buffer) Text() string {
	if b.crlf {
		return strings.Join(b.lines, "\r\n")
	}
	return strings.Join(b.lines, "\n")
}

func (b *Buffer) Version() uint64 { return b.version }

func (b *Buffer) Dirty() bool { return b.state() != b.savedAt }

func (b *Buffer) MarkSaved() {
	b.savedAt = b.state()
	b.saved = slices.Clone(b.lines)
	b.merge = false
}

type LineMark uint8

const (
	LineAdded LineMark = iota + 1
	LineModified
	LineDeleted
)

func SplitLines(text string) []string {
	lines, _ := splitLines(text)
	return lines
}

func LineMarks(old, new []string) map[int]LineMark {
	out := map[int]LineMark{}
	for _, h := range lineHunks(old, new) {
		switch {
		case h.b0 == h.b1:
			l := max(min(h.b0, len(new)-1), 0)
			if _, ok := out[l]; !ok {
				out[l] = LineDeleted
			}
		case h.a0 == h.a1:
			for l := h.b0; l < h.b1; l++ {
				out[l] = LineAdded
			}
		default:
			for l := h.b0; l < h.b1; l++ {
				out[l] = LineModified
			}
		}
	}
	return out
}

func (b *Buffer) Lines() []string { return slices.Clone(b.lines) }

func (b *Buffer) ChangedLines() []int {
	var out []int
	for _, h := range lineHunks(b.saved, b.lines) {
		if h.b0 == h.b1 {
			out = append(out, min(h.b0, len(b.lines)-1))
			continue
		}
		for l := h.b0; l < h.b1; l++ {
			out = append(out, l)
		}
	}
	return slices.Compact(out)
}

func (b *Buffer) state() uint64 {
	if len(b.undo) == 0 {
		return 0
	}
	return b.undo[len(b.undo)-1].id
}

func (b *Buffer) EndPos() Pos {
	last := len(b.lines) - 1
	return Pos{Line: last, Col: b.LineLen(last)}
}

func (b *Buffer) ClampPos(p Pos) Pos {
	p.Line = max(0, min(p.Line, len(b.lines)-1))
	p.Col = max(0, min(p.Col, b.LineLen(p.Line)))
	return p
}

func (b *Buffer) Slice(r Range) string {
	r = Ordered(r.Start, r.End)
	b.mustValid(r.Start, "Slice")
	b.mustValid(r.End, "Slice")
	return b.slice(r)
}

func (b *Buffer) slice(r Range) string {
	first := b.lines[r.Start.Line]
	if r.Start.Line == r.End.Line {
		return first[byteCol(first, r.Start.Col):byteCol(first, r.End.Col)]
	}
	var sb strings.Builder
	sb.WriteString(first[byteCol(first, r.Start.Col):])
	for _, l := range b.lines[r.Start.Line+1 : r.End.Line] {
		sb.WriteByte('\n')
		sb.WriteString(l)
	}
	last := b.lines[r.End.Line]
	sb.WriteByte('\n')
	sb.WriteString(last[:byteCol(last, r.End.Col)])
	return sb.String()
}

func (b *Buffer) valid(p Pos) bool {
	return p.Line >= 0 && p.Line < len(b.lines) && p.Col >= 0 && hasRunes(b.lines[p.Line], p.Col)
}

func hasRunes(s string, n int) bool {
	if n > len(s) {
		return false
	}
	for range s {
		if n == 0 {
			return true
		}
		n--
	}
	return n == 0
}

func (b *Buffer) mustValid(p Pos, op string) {
	if !b.valid(p) {
		panic(fmt.Sprintf("buffer.%s: position %d:%d is outside the text (%d lines, end %d:%d)",
			op, p.Line, p.Col, len(b.lines), b.EndPos().Line, b.EndPos().Col))
	}
}

func byteCol(s string, col int) int {
	if col <= 0 {
		return 0
	}
	n := 0
	for i := range s {
		if n == col {
			return i
		}
		n++
	}
	return len(s)
}
