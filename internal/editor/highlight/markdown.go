package highlight

import (
	"math"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/ThreeDotsLabs/bento/internal/markdown"
)

const markdownLexer = "markdown"

type Markdown struct {
	Chroma Chroma
}

func (m Markdown) Highlight(lines []string) [][]Span {
	out := m.Chroma.Highlight(lines)
	for i, spans := range out {
		out[i] = withoutLexerEmphasis(spans)
	}
	line, lineStart := 0, 0
	var over [][]Span
	for _, sp := range markdown.SourceSpans(strings.Join(lines, "\n")) {
		for line < len(lines) && sp.Start > lineStart+len(lines[line]) {
			lineStart += len(lines[line]) + 1
			line++
		}
		if line >= len(lines) || sp.End > lineStart+len(lines[line]) {
			continue
		}
		if over == nil {
			over = make([][]Span, len(lines))
		}
		text := lines[line]
		start := utf8.RuneCountInString(text[:sp.Start-lineStart])
		over[line] = append(over[line], Span{
			Start: start,
			End:   start + utf8.RuneCountInString(text[sp.Start-lineStart:sp.End-lineStart]),
			Kind:  sourceKind(sp),
			Style: sourceStyle(sp),
		})
	}
	for i := range over {
		out[i] = layer(out[i], over[i])
	}
	fence := false
	for i, text := range lines {
		if t := strings.TrimLeft(text, " "); strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fence = !fence
			continue
		}
		if box := doneTaskRE.FindString(text); box != "" && !fence {
			out[i] = dimmed(out[i], utf8.RuneCountInString(box), utf8.RuneCountInString(text))
		}
	}
	return out
}

var doneTaskRE = regexp.MustCompile(`^(?:[ \t]*>)*[ \t]*(?:[-*+]|\d{1,9}[.)])[ \t]+\[[xX]\][ \t]+`)

func dimmed(spans []Span, from, to int) []Span {
	var out []Span
	pos := from
	for _, sp := range spans {
		if sp.End <= from {
			out = append(out, sp)
			continue
		}
		if sp.Start < from {
			out = append(out, Span{Start: sp.Start, End: from, Kind: sp.Kind, Style: sp.Style})
			sp.Start = from
		}
		if sp.Start > pos {
			out = append(out, Span{Start: pos, End: sp.Start, Kind: Done})
		}
		if sp.Kind != Marker {
			sp.Kind = Done
		}
		out = append(out, sp)
		pos = sp.End
	}
	if pos < to {
		out = append(out, Span{Start: pos, End: to, Kind: Done})
	}
	return out
}

func (m Markdown) Line(text string) []Span {
	indent := len(text) - len(strings.TrimLeft(text, " \t"))
	spans := m.Highlight([]string{text[indent:], ""})[0]
	for i := range spans {
		spans[i].Start += indent
		spans[i].End += indent
	}
	return spans
}

func sourceKind(sp markdown.SourceSpan) Kind {
	if sp.Marker {
		return Marker
	}
	return Plain
}

func sourceStyle(sp markdown.SourceSpan) Style {
	var s Style
	if sp.Bold {
		s |= Bold
	}
	if sp.Italic {
		s |= Italic
	}
	if sp.Strike {
		s |= Strike
	}
	return s
}

func withoutLexerEmphasis(spans []Span) []Span {
	out := spans[:0]
	for _, sp := range spans {
		switch sp.Kind {
		case Emphasis, Strong, Deleted:
			continue
		case Heading:
			sp.Style |= Bold
		}
		out = append(out, sp)
	}
	return out
}

func layer(base, over []Span) []Span {
	if len(over) == 0 {
		return base
	}
	var out []Span
	i, j, pos := 0, 0, 0
	for i < len(base) || j < len(over) {
		if i < len(base) && base[i].End <= pos {
			i++
			continue
		}
		if j < len(over) && over[j].End <= pos {
			j++
			continue
		}
		var under, top *Span
		next := math.MaxInt
		if i < len(base) {
			if base[i].Start <= pos {
				under, next = &base[i], base[i].End
			} else {
				next = base[i].Start
			}
		}
		if j < len(over) {
			if over[j].Start <= pos {
				top, next = &over[j], min(next, over[j].End)
			} else {
				next = min(next, over[j].Start)
			}
		}
		s := Span{Start: pos, End: next}
		if under != nil {
			s.Kind, s.Style = under.Kind, under.Style
		}
		switch {
		case top == nil:
		case top.Kind == Marker:
			s.Kind, s.Style = Marker, 0
		default:
			s.Style |= top.Style
		}
		if under != nil || top != nil {
			out = addSpan(out, s)
		}
		pos = next
	}
	return out
}
