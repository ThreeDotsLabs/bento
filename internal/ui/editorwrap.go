package ui

import (
	"regexp"
	"sort"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
)

func wrapRuneStarts(text string, width int) []int { return wrapRuneStartsHang(text, width, 0) }

func wrapRuneStartsHang(text string, width, hang int) []int {
	starts := []int{0}
	if width <= 0 {
		return starts
	}
	full := width
	runes := []rune(text)
	rowStart, used, brk := 0, 0, -1
	for i, r := range runes {
		w := 1
		if r == '\t' {
			w = cellsPerTab
		} else if c := cellsOfRune(r); c > 1 {
			w = c
		}
		if used+w > width && i > rowStart {
			next := i
			if brk > rowStart {
				next = brk
			}
			starts = append(starts, next)
			rowStart = next
			used = 0
			width = max(full-hang, 1)
			for _, q := range runes[next:i] {
				if q == '\t' {
					used += cellsPerTab
				} else {
					used += max(1, cellsOfRune(q))
				}
			}
			brk = -1
		}
		used += w
		if r == ' ' || r == '\t' {
			brk = i + 1
		}
	}
	return starts
}

func cellsOfRune(r rune) int { return cells(string(r)) }

var mdMarkerRE = regexp.MustCompile(`^(?:(?:[-*+]|\d{1,9}[.)])[ \t]+(?:\[[ xX]\][ \t]+)?|(?:>[ \t]?)+)`)

func wrapHang(text string, md, inFence bool) int {
	runes := []rune(text)
	i := 0
	for i < len(runes) && (runes[i] == ' ' || runes[i] == '\t') {
		i++
	}
	if md && !inFence {
		if m := mdMarkerRE.FindString(string(runes[i:])); m != "" {
			i += len([]rune(m))
		}
	}
	if i >= len(runes) {
		return 0
	}
	return cellsBefore(text, i)
}

func fenceState(line string, in bool) (code, after bool) {
	t := strings.TrimLeft(line, " ")
	if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
		return true, !in
	}
	return in, in
}

func (u *UI) editorWraps(st *editorState) bool {
	_, _, pane, ok := u.state.Pane(st.paneID)
	if !ok {
		return false
	}
	return pane.WrapsIn(u.state.Settings.Editor)
}

func (u *UI) toggleEditorWrap(st *editorState) {
	w := core.WrapOn
	if u.editorWraps(st) {
		w = core.WrapOff
	}
	u.sink.Push(core.SetEditorWrap{PaneID: st.paneID, Wrap: w})
}

func (v *editorPane) wrapWidth(u *UI, st *editorState) int {
	if !u.editorWraps(st) || v.cellW == 0 || st.viewW == 0 {
		return 0
	}
	w := st.viewW - st.gutterW - v.cellW*2
	return max(w/v.cellW, 8)
}

func (v *editorPane) wrapLayout(u *UI, st *editorState) {
	width := v.wrapWidth(u, st)
	indent := !u.state.Settings.Editor.WrapNoIndent
	if st.wrap.width == width && st.wrap.indent == indent && st.wrap.version == st.buf.Version() && (width == 0 || st.wrap.prefix != nil) {
		return
	}
	st.layWrap(width, indent)
}

func (st *editorState) layWrap(width int, indent bool) {
	st.wrap.width, st.wrap.indent, st.wrap.version = width, indent, st.buf.Version()
	st.wrap.starts, st.wrap.hang = nil, nil
	if width == 0 {
		st.wrap.prefix = nil
		return
	}
	n := st.buf.LineCount()
	st.wrap.prefix = make([]int32, n+1)
	st.wrap.starts = make([][]int, n)
	if indent {
		st.wrap.hang = make([]int, n)
	}
	md := isMarkdownPath(st.path)
	fence := false
	rows := int32(0)
	for i := range n {
		st.wrap.prefix[i] = rows
		text := st.buf.Line(i)
		hang := 0
		if indent {
			code := false
			if md {
				code, fence = fenceState(text, fence)
			}
			hang = min(wrapHang(text, md, code), width/2)
			st.wrap.hang[i] = hang
		}
		starts := wrapRuneStartsHang(text, width, hang)
		st.wrap.starts[i] = starts
		rows += int32(len(starts))
	}
	st.wrap.prefix[n] = rows
}

func (st *editorState) rowIndent(line, row int) int {
	if row == 0 || line >= len(st.wrap.hang) {
		return 0
	}
	return st.wrap.hang[line]
}

func (st *editorState) rowsBefore(line int) int {
	if st.wrap.prefix == nil {
		return line
	}
	line = min(max(line, 0), len(st.wrap.prefix)-1)
	return int(st.wrap.prefix[line])
}

func (st *editorState) rowStarts(line int) []int {
	if st.wrap.starts == nil || line >= len(st.wrap.starts) {
		return []int{0}
	}
	return st.wrap.starts[line]
}

func (st *editorState) lineRows(line int) int { return len(st.rowStarts(line)) }

func (st *editorState) rowOf(line, col int) (row, start int) {
	starts := st.rowStarts(line)
	row = sort.Search(len(starts), func(i int) bool { return starts[i] > col }) - 1
	row = max(row, 0)
	return row, starts[row]
}

func (st *editorState) lineOfRow(row int) int {
	if st.wrap.prefix == nil {
		return row
	}
	n := len(st.wrap.prefix) - 1
	i := sort.Search(n, func(i int) bool { return int(st.wrap.prefix[i+1]) > row })
	return min(i, n-1)
}

func (v *editorPane) caretXY(st *editorState, p buffer.Pos) (x, y int) {
	text := st.buf.Line(p.Line)
	row, start := st.rowOf(p.Line, p.Col)
	x = v.colX(st.rowIndent(p.Line, row) + cellsBefore(text, p.Col) - cellsBefore(text, start))
	y = v.lineTop(st, p.Line) + row*v.cellH
	return x, y
}

func (v *editorPane) columnSelect(st *editorState, anchor, head buffer.Pos) {
	aCells := cellsBefore(st.buf.Line(anchor.Line), anchor.Col)
	hCells := cellsBefore(st.buf.Line(head.Line), head.Col)
	from, to := min(anchor.Line, head.Line), max(anchor.Line, head.Line)
	var sels []buffer.Selection
	for l := from; l <= to; l++ {
		text := st.buf.Line(l)
		a := buffer.Pos{Line: l, Col: runeAtCells(text, aCells)}
		h := buffer.Pos{Line: l, Col: runeAtCells(text, hCells)}
		sels = append(sels, buffer.Selection{Anchor: a, Head: h, Goal: -1})
	}
	st.sels = sels
	st.primary = len(sels) - 1
	if head.Line < anchor.Line {
		st.primary = 0
	}
}

func (st *editorState) rowEnd(line, row int) int {
	starts := st.rowStarts(line)
	if row+1 < len(starts) {
		return starts[row+1]
	}
	return st.buf.LineLen(line)
}

func (st *editorState) rowX(p buffer.Pos) int {
	text := st.buf.Line(p.Line)
	row, start := st.rowOf(p.Line, p.Col)
	return st.rowIndent(p.Line, row) + cellsBefore(text, p.Col) - cellsBefore(text, start)
}

func (st *editorState) colAtRowX(line, row, x int) int {
	text := st.buf.Line(line)
	rs, re := st.rowStarts(line)[row], st.rowEnd(line, row)
	col := runeAtCells(text, cellsBefore(text, rs)+max(x-st.rowIndent(line, row), 0))
	if row+1 < st.lineRows(line) && re > rs {
		re--
	}
	return min(max(col, rs), re)
}

func (st *editorState) rowStep(p buffer.Pos, dir, goal int) (buffer.Pos, bool) {
	row, _ := st.rowOf(p.Line, p.Col)
	line := p.Line
	switch {
	case dir < 0 && row > 0:
		row--
	case dir < 0 && line > 0:
		line--
		row = st.lineRows(line) - 1
	case dir > 0 && row+1 < st.lineRows(line):
		row++
	case dir > 0 && line+1 < st.buf.LineCount():
		line, row = line+1, 0
	default:
		return p, false
	}
	return buffer.Pos{Line: line, Col: st.colAtRowX(line, row, goal)}, true
}
