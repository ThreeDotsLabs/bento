package codeview

import (
	"regexp"
	"sort"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func WrapRuneStarts(text string, width int) []int { return WrapRuneStartsHang(text, width, 0) }

func WrapRuneStartsHang(text string, width, hang int) []int {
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
			w = uiview.CellsPerTab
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
					used += uiview.CellsPerTab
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

func cellsOfRune(r rune) int { return uiview.Cells(string(r)) }

var mdMarkerRE = regexp.MustCompile(`^(?:(?:[-*+]|\d{1,9}[.)])[ \t]+(?:\[[ xX]\][ \t]+)?|(?:>[ \t]?)+)`)

func WrapHang(text string, md, inFence bool) int {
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
	return CellsBefore(text, i)
}

func FenceState(line string, in bool) (code, after bool) {
	t := strings.TrimLeft(line, " ")
	if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
		return true, !in
	}
	return in, in
}

func (u *CodeView) editorWraps(st *EditorState) bool {
	_, _, pane, ok := u.State().Pane(st.paneID)
	if !ok {
		return false
	}
	return pane.WrapsIn(u.State().Settings.Editor)
}

func (u *CodeView) toggleEditorWrap(st *EditorState) {
	w := core.WrapOn
	if u.editorWraps(st) {
		w = core.WrapOff
	}
	u.Sink().Push(core.SetEditorWrap{PaneID: st.paneID, Wrap: w})
}

func (v *EditorPane) wrapWidth(u *CodeView, st *EditorState) int {
	if !u.editorWraps(st) || v.CellW == 0 || st.viewW == 0 {
		return 0
	}
	w := st.viewW - st.GutterW - v.CellW*2
	return max(w/v.CellW, 8)
}

func (v *EditorPane) wrapLayout(u *CodeView, st *EditorState) {
	width := v.wrapWidth(u, st)
	indent := !u.State().Settings.Editor.WrapNoIndent
	if st.wrap.width == width && st.wrap.indent == indent && st.wrap.version == st.Buf.Version() && (width == 0 || st.wrap.prefix != nil) {
		return
	}
	st.LayWrap(width, indent)
}

func (st *EditorState) LayWrap(width int, indent bool) {
	st.wrap.width, st.wrap.indent, st.wrap.version = width, indent, st.Buf.Version()
	st.wrap.starts, st.wrap.hang = nil, nil
	if width == 0 {
		st.wrap.prefix = nil
		return
	}
	n := st.Buf.LineCount()
	st.wrap.prefix = make([]int32, n+1)
	st.wrap.starts = make([][]int, n)
	if indent {
		st.wrap.hang = make([]int, n)
	}
	md := IsMarkdownPath(st.Path)
	fence := false
	rows := int32(0)
	for i := range n {
		st.wrap.prefix[i] = rows
		text := st.Buf.Line(i)
		hang := 0
		if indent {
			code := false
			if md {
				code, fence = FenceState(text, fence)
			}
			hang = min(WrapHang(text, md, code), width/2)
			st.wrap.hang[i] = hang
		}
		starts := WrapRuneStartsHang(text, width, hang)
		st.wrap.starts[i] = starts
		rows += int32(len(starts))
	}
	st.wrap.prefix[n] = rows
}

func (st *EditorState) RowIndent(line, row int) int {
	if row == 0 || line >= len(st.wrap.hang) {
		return 0
	}
	return st.wrap.hang[line]
}

func (st *EditorState) rowsBefore(line int) int {
	if st.wrap.prefix == nil {
		return line
	}
	line = min(max(line, 0), len(st.wrap.prefix)-1)
	return int(st.wrap.prefix[line])
}

func (st *EditorState) RowStarts(line int) []int {
	if st.wrap.starts == nil || line >= len(st.wrap.starts) {
		return []int{0}
	}
	return st.wrap.starts[line]
}

func (st *EditorState) lineRows(line int) int { return len(st.RowStarts(line)) }

func (st *EditorState) rowOf(line, col int) (row, start int) {
	starts := st.RowStarts(line)
	row = sort.Search(len(starts), func(i int) bool { return starts[i] > col }) - 1
	row = max(row, 0)
	return row, starts[row]
}

func (st *EditorState) lineOfRow(row int) int {
	if st.wrap.prefix == nil {
		return row
	}
	n := len(st.wrap.prefix) - 1
	i := sort.Search(n, func(i int) bool { return int(st.wrap.prefix[i+1]) > row })
	return min(i, n-1)
}

func (v *EditorPane) caretXY(st *EditorState, p buffer.Pos) (x, y int) {
	text := st.Buf.Line(p.Line)
	row, start := st.rowOf(p.Line, p.Col)
	x = v.ColX(st.RowIndent(p.Line, row) + CellsBefore(text, p.Col) - CellsBefore(text, start))
	y = v.LineTop(st, p.Line) + row*v.CellH
	return x, y
}

func (v *EditorPane) columnSelect(st *EditorState, anchor, head buffer.Pos) {
	aCells := CellsBefore(st.Buf.Line(anchor.Line), anchor.Col)
	hCells := CellsBefore(st.Buf.Line(head.Line), head.Col)
	from, to := min(anchor.Line, head.Line), max(anchor.Line, head.Line)
	var sels []buffer.Selection
	for l := from; l <= to; l++ {
		text := st.Buf.Line(l)
		a := buffer.Pos{Line: l, Col: RuneAtCells(text, aCells)}
		h := buffer.Pos{Line: l, Col: RuneAtCells(text, hCells)}
		sels = append(sels, buffer.Selection{Anchor: a, Head: h, Goal: -1})
	}
	st.Sels = sels
	st.Primary = len(sels) - 1
	if head.Line < anchor.Line {
		st.Primary = 0
	}
}

func (st *EditorState) rowEnd(line, row int) int {
	starts := st.RowStarts(line)
	if row+1 < len(starts) {
		return starts[row+1]
	}
	return st.Buf.LineLen(line)
}

func (st *EditorState) RowX(p buffer.Pos) int {
	text := st.Buf.Line(p.Line)
	row, start := st.rowOf(p.Line, p.Col)
	return st.RowIndent(p.Line, row) + CellsBefore(text, p.Col) - CellsBefore(text, start)
}

func (st *EditorState) ColAtRowX(line, row, x int) int {
	text := st.Buf.Line(line)
	rs, re := st.RowStarts(line)[row], st.rowEnd(line, row)
	col := RuneAtCells(text, CellsBefore(text, rs)+max(x-st.RowIndent(line, row), 0))
	if row+1 < st.lineRows(line) && re > rs {
		re--
	}
	return min(max(col, rs), re)
}

func (st *EditorState) RowStep(p buffer.Pos, dir, goal int) (buffer.Pos, bool) {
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
	case dir > 0 && line+1 < st.Buf.LineCount():
		line, row = line+1, 0
	default:
		return p, false
	}
	return buffer.Pos{Line: line, Col: st.ColAtRowX(line, row, goal)}, true
}
