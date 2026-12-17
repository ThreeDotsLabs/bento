package gitdiff

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
)

const diffContext = 3

const noNewline = "\x00\\ No newline"

const diffBudget = 20_000_000

func DiffTexts(path, oldText, newText string) (d FileDiff, ok bool) {
	a, b := keyedLines(oldText), keyedLines(newText)
	changes, ok := buffer.LineChanges(a, b, diffBudget/max(len(a)+len(b), 1))
	if !ok {
		return FileDiff{Path: path}, false
	}
	d = FileDiff{Path: path}
	for i := 0; i < len(changes); {
		j := i + 1
		for j < len(changes) && changes[j].Old0-changes[j-1].Old1 <= 2*diffContext {
			j++
		}
		d.Hunks = append(d.Hunks, hunkOf(a, b, changes[i:j]))
		i = j
	}
	return d, true
}

func keyedLines(text string) []string {
	lines := SplitLines(text)
	if n := len(lines); n > 0 && !strings.HasSuffix(text, "\n") {
		lines[n-1] += noNewline
	}
	return lines
}

func lineOf(kind LineKind, keyed string, oldNo, newNo int) Line {
	text, noNL := strings.CutSuffix(keyed, noNewline)
	return Line{Kind: kind, Text: text, OldNo: oldNo, NewNo: newNo, NoNewline: noNL}
}

func hunkOf(a, b []string, cs []buffer.LineChange) Hunk {
	first, last := cs[0], cs[len(cs)-1]
	lead := min(diffContext, first.Old0)
	trail := min(diffContext, len(a)-last.Old1)
	o0, n0 := first.Old0-lead, first.New0-lead
	h := Hunk{Header: funcLine(a, o0)}
	o, n := o0, n0
	context := func(until int) {
		for ; o < until; o, n = o+1, n+1 {
			h.Lines = append(h.Lines, lineOf(Context, a[o], o+1, n+1))
		}
	}
	for _, c := range cs {
		context(c.Old0)
		for ; o < c.Old1; o++ {
			h.Lines = append(h.Lines, lineOf(Removed, a[o], o+1, 0))
		}
		for ; n < c.New1; n++ {
			h.Lines = append(h.Lines, lineOf(AddedLine, b[n], 0, n+1))
		}
	}
	context(last.Old1 + trail)
	h.OldStart, h.OldLines = rangeStart(o0, o-o0), o-o0
	h.NewStart, h.NewLines = rangeStart(n0, n-n0), n-n0
	h.ID = hunkID(h)
	return h
}

func rangeStart(first, count int) int {
	if count == 0 {
		return first
	}
	return first + 1
}

func funcLine(a []string, before int) string {
	for i := min(before, len(a)) - 1; i >= 0; i-- {
		l, _ := strings.CutSuffix(a[i], noNewline)
		if l == "" {
			continue
		}
		if c := l[0]; c == '_' || c == '$' || (c|0x20 >= 'a' && c|0x20 <= 'z') {
			if len(l) > 80 {
				l = l[:80]
			}
			return strings.TrimRight(l, " \t\r")
		}
	}
	return ""
}

func NewSide(old []string, d FileDiff) (lines []string, ok bool) {
	next := 0
	for _, h := range d.Hunks {
		start := h.OldStart - 1
		if h.OldLines == 0 {
			start = h.OldStart
		}
		if start < next || start > len(old) {
			return nil, false
		}
		lines = append(lines, old[next:start]...)
		next = start
		for _, l := range h.Lines {
			switch l.Kind {
			case Context, Removed:
				if next >= len(old) || old[next] != l.Text {
					return nil, false
				}
				next++
				if l.Kind == Context {
					lines = append(lines, l.Text)
				}
			case AddedLine:
				lines = append(lines, l.Text)
			}
		}
	}
	return append(lines, old[next:]...), true
}

func AddedText(path, text string) FileDiff {
	b := keyedLines(text)
	if len(b) == 0 {
		return FileDiff{Path: path}
	}
	return FileDiff{Path: path, Hunks: []Hunk{hunkOf(nil, b, []buffer.LineChange{{Old0: 0, Old1: 0, New0: 0, New1: len(b)}})}}
}
