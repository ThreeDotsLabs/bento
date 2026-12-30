package codeview

import (
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

type mdEmphasis struct {
	chars string
	width int
	has   func(l, r int) bool
}

var (
	mdBold   = mdEmphasis{chars: "*_", width: 2, has: func(l, r int) bool { return l >= 2 && r >= 2 }}
	mdItalic = mdEmphasis{chars: "*_", width: 1, has: func(l, r int) bool { return l%2 == 1 && r%2 == 1 }}
	mdStrike = mdEmphasis{chars: "~", width: 2, has: func(l, r int) bool { return l >= 2 && r >= 2 }}
	mdCode   = mdEmphasis{chars: "`", has: func(l, r int) bool { return l >= 1 && l == r }}
)

func mdStyleFor(a keymap.Action) (mdEmphasis, bool) {
	switch a {
	case keymap.MarkdownBold:
		return mdBold, true
	case keymap.MarkdownItalic:
		return mdItalic, true
	case keymap.MarkdownStrike:
		return mdStrike, true
	case keymap.MarkdownCode:
		return mdCode, true
	}
	return mdEmphasis{}, false
}

type mdChange struct {
	edits []buffer.Edit
	land  func(mapPos func(buffer.Pos, buffer.Bias) buffer.Pos) buffer.Selection
}

func (v *EditorPane) markdownStyle(u *CodeView, st *EditorState, a keymap.Action, now time.Time) {
	edits, land := MdStyleBatch(st.Buf, st.Sels, a)
	if len(edits) == 0 {
		return
	}
	v.applyEdits(u, st, edits, buffer.KindOther, now)
	st.setSelections(land(func(p buffer.Pos, b buffer.Bias) buffer.Pos {
		return st.Buf.ClampPos(buffer.MapPos(p, edits, b))
	}))
	st.Buf.SetSelectionsAfter(st.Sels)
}

func MdStyleBatch(buf *buffer.Buffer, sels []buffer.Selection, a keymap.Action) ([]buffer.Edit, func(func(buffer.Pos, buffer.Bias) buffer.Pos) []buffer.Selection) {
	changes := make([]mdChange, len(sels))
	for i, s := range sels {
		if style, ok := mdStyleFor(a); ok {
			changes[i] = mdToggle(buf, s, style)
		} else {
			changes[i] = mdToggleLink(buf, s)
		}
	}
	return mdBatch(sels, changes)
}

func mdBatch(sels []buffer.Selection, changes []mdChange) ([]buffer.Edit, func(func(buffer.Pos, buffer.Bias) buffer.Pos) []buffer.Selection) {
	edits := mdMergeEdits(changes)
	before := append([]buffer.Selection(nil), sels...)
	return edits, func(mapPos func(buffer.Pos, buffer.Bias) buffer.Pos) []buffer.Selection {
		out := make([]buffer.Selection, len(before))
		for i, c := range changes {
			if c.land == nil {
				out[i] = buffer.Selection{Anchor: mapPos(before[i].Anchor, buffer.Right), Head: mapPos(before[i].Head, buffer.Right), Goal: -1}
				continue
			}
			out[i] = c.land(mapPos)
		}
		return out
	}
}

func mdMergeEdits(changes []mdChange) []buffer.Edit {
	var edits []buffer.Edit
	for i := range changes {
		ok := true
		for _, e := range changes[i].edits {
			for _, o := range edits {
				if mdEditsClash(e.Range, o.Range) {
					ok = false
				}
			}
		}
		if !ok {
			changes[i] = mdChange{}
			continue
		}
		edits = append(edits, changes[i].edits...)
	}
	sort.SliceStable(edits, func(i, j int) bool { return edits[i].Range.Start.Less(edits[j].Range.Start) })
	out := edits[:0]
	for _, e := range edits {
		if n := len(out); n > 0 && e.Text == "" && out[n-1].Text == "" && out[n-1].Range.End == e.Range.Start {
			out[n-1].Range.End = e.Range.End
			continue
		}
		out = append(out, e)
	}
	return out
}

func mdEditsClash(a, b buffer.Range) bool {
	if a.Start == b.Start {
		return true
	}
	return a.Start.Less(b.End) && b.Start.Less(a.End)
}

func mdToggle(buf *buffer.Buffer, s buffer.Selection, style mdEmphasis) mdChange {
	r := s.Range()
	if r.Empty() {
		return mdToggleCaret(buf, r.Start, style)
	}
	startLine, endLine := []rune(buf.Line(r.Start.Line)), []rune(buf.Line(r.End.Line))
	if l, ok := mdRunsAround(startLine, r.Start.Col, endLine, r.End.Col, style); ok {
		w := mdRemoveWidth(style, l)
		return mdChange{edits: []buffer.Edit{
			{Range: buffer.Range{Start: buffer.Pos{Line: r.Start.Line, Col: r.Start.Col - w}, End: r.Start}},
			{Range: buffer.Range{Start: r.End, End: buffer.Pos{Line: r.End.Line, Col: r.End.Col + w}}},
		}}
	}
	if w, ok := mdRunsInside(startLine, r.Start.Col, endLine, r.End.Col, r.Start.Line == r.End.Line, style); ok {
		return mdChange{edits: []buffer.Edit{
			{Range: buffer.Range{Start: r.Start, End: buffer.Pos{Line: r.Start.Line, Col: r.Start.Col + w}}},
			{Range: buffer.Range{Start: buffer.Pos{Line: r.End.Line, Col: r.End.Col - w}, End: r.End}},
		}}
	}
	from, to := r.Start, r.End
	for from.Less(to) && from.Col < len(startLine) && unicode.IsSpace(startLine[from.Col]) {
		from.Col++
	}
	for from.Less(to) && to.Col > 0 && unicode.IsSpace(endLine[to.Col-1]) {
		to.Col--
	}
	if !from.Less(to) {
		from, to = r.Start, r.End
	}
	marker := mdMarker(style, buf.Slice(buffer.Range{Start: from, End: to}))
	return mdChange{
		edits: []buffer.Edit{
			{Range: buffer.Range{Start: from, End: from}, Text: marker},
			{Range: buffer.Range{Start: to, End: to}, Text: marker},
		},
		land: mdLandInside(s, buffer.Range{Start: from, End: to}),
	}
}

func mdLandInside(s buffer.Selection, r buffer.Range) func(func(buffer.Pos, buffer.Bias) buffer.Pos) buffer.Selection {
	return func(mapPos func(buffer.Pos, buffer.Bias) buffer.Pos) buffer.Selection {
		start, end := mapPos(r.Start, buffer.Right), mapPos(r.End, buffer.Left)
		if s.Head.Less(s.Anchor) {
			return buffer.Selection{Anchor: end, Head: start, Goal: -1}
		}
		return buffer.Selection{Anchor: start, Head: end, Goal: -1}
	}
}

func mdToggleCaret(buf *buffer.Buffer, p buffer.Pos, style mdEmphasis) mdChange {
	line := []rune(buf.Line(p.Line))
	if open, close, w, ok := mdSpanAt(line, p.Col, style); ok {
		return mdChange{edits: []buffer.Edit{
			{Range: buffer.Range{Start: buffer.Pos{Line: p.Line, Col: open}, End: buffer.Pos{Line: p.Line, Col: open + w}}},
			{Range: buffer.Range{Start: buffer.Pos{Line: p.Line, Col: close}, End: buffer.Pos{Line: p.Line, Col: close + w}}},
		}}
	}
	marker := mdMarker(style, "")
	return mdChange{
		edits: []buffer.Edit{{Range: buffer.Range{Start: p, End: p}, Text: marker + marker}},
		land: func(mapPos func(buffer.Pos, buffer.Bias) buffer.Pos) buffer.Selection {
			at := mapPos(p, buffer.Left)
			at.Col += len([]rune(marker))
			return buffer.Caret(at)
		},
	}
}

func mdMarker(style mdEmphasis, inner string) string {
	c := string(style.chars[0])
	if style.width > 0 {
		return strings.Repeat(c, style.width)
	}
	longest, run := 0, 0
	for _, r := range inner {
		if string(r) == c {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	return strings.Repeat(c, longest+1)
}

func mdRemoveWidth(style mdEmphasis, n int) int {
	if style.width == 0 {
		return n
	}
	return style.width
}

func mdRun(line []rune, col, dir int, c rune) int {
	n := 0
	if dir < 0 {
		for i := col - 1; i >= 0 && line[i] == c; i-- {
			n++
		}
		return n
	}
	for i := col; i < len(line) && line[i] == c; i++ {
		n++
	}
	return n
}

func mdRunsAround(startLine []rune, start int, endLine []rune, end int, style mdEmphasis) (int, bool) {
	for _, c := range style.chars {
		l, r := mdRun(startLine, start, -1, c), mdRun(endLine, end, 1, c)
		if style.has(l, r) {
			return l, true
		}
	}
	return 0, false
}

func mdRunsInside(startLine []rune, start int, endLine []rune, end int, oneLine bool, style mdEmphasis) (int, bool) {
	for _, c := range style.chars {
		l, r := mdRun(startLine, start, 1, c), mdRun(endLine, end, -1, c)
		if oneLine && l >= end-start {
			continue
		}
		if style.has(l, r) {
			w := mdRemoveWidth(style, l)
			if oneLine && 2*w >= end-start {
				continue
			}
			return w, true
		}
	}
	return 0, false
}

func mdSpanAt(line []rune, col int, style mdEmphasis) (open, close, w int, ok bool) {
	for _, c := range style.chars {
		oe := col
		for oe > 0 && line[oe-1] != c {
			oe--
		}
		cs := col
		for cs < len(line) && line[cs] != c {
			cs++
		}
		if oe == 0 || cs == len(line) {
			continue
		}
		l, r := mdRun(line, oe, -1, c), mdRun(line, cs, 1, c)
		if oe == cs || !style.has(l, r) {
			continue
		}
		if unicode.IsSpace(line[oe]) || unicode.IsSpace(line[cs-1]) {
			continue
		}
		w := mdRemoveWidth(style, l)
		return oe - w, cs, w, true
	}
	return 0, 0, 0, false
}

func mdToggleLink(buf *buffer.Buffer, s buffer.Selection) mdChange {
	r := s.Range()
	if r.Start.Line == r.End.Line {
		line := []rune(buf.Line(r.Start.Line))
		if open, mid, close, ok := mdLinkAt(line, r.Start.Col, r.End.Col); ok {
			n := r.Start.Line
			return mdChange{edits: []buffer.Edit{
				{Range: buffer.Range{Start: buffer.Pos{Line: n, Col: open}, End: buffer.Pos{Line: n, Col: open + 1}}},
				{Range: buffer.Range{Start: buffer.Pos{Line: n, Col: mid}, End: buffer.Pos{Line: n, Col: close + 1}}},
			}}
		}
	}
	if r.Empty() {
		return mdChange{
			edits: []buffer.Edit{{Range: r, Text: "[]()"}},
			land: func(mapPos func(buffer.Pos, buffer.Bias) buffer.Pos) buffer.Selection {
				at := mapPos(r.Start, buffer.Left)
				at.Col++
				return buffer.Caret(at)
			},
		}
	}
	return mdChange{
		edits: []buffer.Edit{
			{Range: buffer.Range{Start: r.Start, End: r.Start}, Text: "["},
			{Range: buffer.Range{Start: r.End, End: r.End}, Text: "]()"},
		},
		land: func(mapPos func(buffer.Pos, buffer.Bias) buffer.Pos) buffer.Selection {
			at := mapPos(r.End, buffer.Left)
			at.Col += 2
			return buffer.Caret(at)
		},
	}
}

func mdLinkAt(line []rune, from, to int) (open, mid, close int, ok bool) {
	for i := 0; i < len(line); i++ {
		if line[i] != '[' || i > 0 && line[i-1] == '!' {
			continue
		}
		m := i + 1
		for m < len(line) && line[m] != ']' {
			m++
		}
		if m+1 >= len(line) || line[m+1] != '(' {
			continue
		}
		c := m + 2
		for c < len(line) && line[c] != ')' {
			c++
		}
		if c == len(line) {
			continue
		}
		if i <= from && to <= c+1 {
			return i, m, c, true
		}
		i = c
	}
	return 0, 0, 0, false
}
