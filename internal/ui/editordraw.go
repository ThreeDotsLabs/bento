package ui

import (
	"fmt"
	"image"
	"image/color"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/editor/highlight"
	"github.com/ThreeDotsLabs/bento/internal/lang"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/vim"
)

type imagePoint = image.Point

const gutterPad unit.Dp = 10

const (
	gutterIcon unit.Dp = 16
	textInset  unit.Dp = 8
)

func (v *editorPane) measure(u *UI, gtx layout.Context) {
	size, family, weight := u.editorFontSize(), u.state.Settings.TerminalFont, u.editorWeight()
	if v.cellH != 0 && v.fontSize == size && v.fontFamily == family && v.fontWeight == weight && v.metric == gtx.Metric {
		return
	}
	v.fontSize, v.fontFamily, v.fontWeight, v.metric = size, family, weight, gtx.Metric
	var ops op.Ops
	m := layout.Context{Ops: &ops, Constraints: layout.Constraints{Max: image.Pt(1000, 1000)}, Metric: gtx.Metric}
	dims := u.label(u.editorFont(gtx, false), size, theme.Text, "M").Layout(m)
	v.cellW = u.cellWidth(gtx, u.editorFont(gtx, false), size)
	v.cellH = int(float32(dims.Size.Y)*1.2 + 0.5)
	v.textH, v.ascent = dims.Size.Y, dims.Size.Y-dims.Baseline
}

func (v *editorPane) colX(col int) int { return col * v.cellW }

func cellsBefore(line string, col int) int {
	cellsSoFar, i := 0, 0
	for text := line; text != "" && i < col; {
		glyph, w, rest := cluster(text)
		cellsSoFar += w
		i += utf8.RuneCountInString(glyph)
		text = rest
	}
	return cellsSoFar
}

func runeAtCells(line string, target int) int {
	col, cellsSoFar := 0, 0
	for text := line; text != ""; {
		glyph, w, rest := cluster(text)
		if cellsSoFar+w/2 >= target {
			return col
		}
		cellsSoFar += w
		col += utf8.RuneCountInString(glyph)
		text = rest
	}
	return col
}

const branchMarkGap unit.Dp = 3

func (v *editorPane) drawBranchMark(gtx layout.Context, mark buffer.LineMark, x, y, lineH int) {
	w := gtx.Dp(3)
	switch mark {
	case buffer.LineAdded:
		fillRectAt(gtx, image.Rect(x, y, x+w, y+lineH), theme.TreeAdded)
	case buffer.LineModified:
		fillRectAt(gtx, image.Rect(x, y, x+w, y+lineH), theme.TreeModified)
	case buffer.LineDeleted:
		fillRectAt(gtx, image.Rect(x, y-gtx.Dp(1), x+gtx.Dp(6), y+gtx.Dp(2)), theme.TextDim)
	}
}

func (v *editorPane) gutterWidth(gtx layout.Context, st *editorState) int {
	digits := max(len(strconv.Itoa(st.buf.LineCount())), 3)
	return gtx.Dp(theme.PadSmall)*2 + digits*v.cellW + gtx.Dp(gutterPad) + gtx.Dp(gutterIcon) + gtx.Dp(textInset)
}

func (v *editorPane) gutterEdge(gtx layout.Context, st *editorState) int {
	return st.gutterW - gtx.Dp(textInset)
}

func (v *editorPane) posAt(st *editorState, pt image.Point) buffer.Pos {
	if v.cellH == 0 || st.buf == nil {
		return buffer.Pos{}
	}
	line := v.lineAt(st, pt.Y+st.scrollY)
	top := v.lineTop(st, line) - st.scrollY
	if pt.Y >= top+v.lineHeight(st, line) {
		return buffer.Pos{Line: line, Col: st.buf.LineLen(line)}
	}
	starts := st.rowStarts(line)
	row := min(max((pt.Y-top)/v.cellH, 0), len(starts)-1)
	text := st.buf.Line(line)
	x := pt.X - st.gutterW + st.scrollX - v.colX(st.rowIndent(line, row))
	if x < 0 {
		return buffer.Pos{Line: line, Col: starts[row]}
	}
	cell := float32(max(v.cellW, 1))
	rowCells := cellsBefore(text, starts[row])
	col := runeAtCells(text, rowCells+int(float32(x)/cell+0.5))
	if row+1 < len(starts) {
		col = min(col, starts[row+1])
	}
	return buffer.Pos{Line: line, Col: col}
}

func (st *editorState) maxLineCells() int {
	if st.widthVer == st.buf.Version() && st.width > 0 {
		return st.width
	}
	w := 0
	for i := range st.buf.LineCount() {
		if c := cells(st.buf.Line(i)); c > w {
			w = c
		}
	}
	st.width, st.widthVer = w, st.buf.Version()
	return w
}

func (v *editorPane) clampScroll(st *editorState) {
	if st.buf == nil || v.cellH == 0 {
		return
	}
	maxY := max(0, st.rowsBefore(st.buf.LineCount())*v.cellH+st.totalExtra()-st.viewH+v.cellH)
	st.scrollY = min(max(st.scrollY, 0), maxY)
	textW := st.viewW - st.gutterW
	maxX := max(0, v.colX(st.maxLineCells())+v.cellW*2-textW)
	if st.wrap.width > 0 {
		maxX = 0
	}
	st.scrollX = min(max(st.scrollX, 0), maxX)
}

func (st *editorState) revealCaret(v *editorPane, gtx layout.Context, centre bool) {
	if st.buf == nil || v.cellH == 0 || st.viewH == 0 {
		st.pendingReveal, st.pendingCentre = true, centre
		return
	}
	st.pendingReveal = false
	c := st.caret()
	x, y := v.caretXY(st, c)
	if centre {
		st.scrollY = y - st.viewH/2
	} else if y < st.scrollY {
		st.scrollY = y
	} else if y+v.cellH > st.scrollY+st.viewH {
		st.scrollY = y + v.cellH - st.viewH
	}
	textW := st.viewW - st.gutterW
	if x < st.scrollX {
		st.scrollX = max(0, x-v.cellW*4)
	} else if x+v.cellW > st.scrollX+textW {
		st.scrollX = x + v.cellW*4 - textW
	}
	v.clampScroll(st)
}

func (v *editorPane) draw(u *UI, gtx layout.Context, st *editorState, wt core.Worktree) {
	size := gtx.Constraints.Max
	st.viewW, st.viewH = size.X, size.Y
	st.gutterW = v.gutterWidth(gtx, st)
	v.wrapLayout(u, st)
	if st.pendingReveal {
		st.revealCaret(v, gtx, st.pendingCentre)
	}
	v.clampScroll(st)
	v.dragScrollbars(gtx, st, size)
	v.updateVCS(u, st)
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &st.tag)
	semanticArea(gtx, "editor:text")
	wrapState := "off"
	if st.wrap.width > 0 {
		wrapState = "on"
	}
	wc := clip.Rect{Max: image.Pt(1, 1)}.Push(gtx.Ops)
	semanticArea(gtx, "editor:wrap:"+wrapState)
	wc.Pop()
	fill(gtx, theme.Bg)
	edge := v.gutterEdge(gtx, st)
	fillRectAt(gtx, image.Rect(0, 0, edge, size.Y), theme.Surface)
	fillRectAt(gtx, image.Rect(edge-1, 0, edge, size.Y), theme.Border)
	digits := max(len(strconv.Itoa(n0(st))), 3)
	numRight := gtx.Dp(theme.PadSmall) + digits*v.cellW

	n := st.buf.LineCount()
	first := v.lineAt(st, st.scrollY)
	caretLines := map[int]bool{}
	for _, s := range st.sels {
		caretLines[s.Head.Line] = true
	}
	flash := !st.flashUntil.IsZero() && gtx.Now.Before(st.flashUntil)
	if flash {
		u.wakeAt(st.flashUntil)
	}
	f := u.editorFont(gtx, false)
	textX := st.gutterW - st.scrollX
	arrows := v.arrows(u, st)
	branch := st.branchMarks
	allSpans := v.semanticSpans(u, st)
	inlineLine := v.inlineBlameLine(u, st)
	if c := &u.review.composer; !c.open || c.pane != st.paneID {
		st.composerSeen = false
	}
	plusLine, plusOn := v.plusLine(u, st)
	currentMatch := st.currentMatch()
	cmFirst, cmLast, commenting := v.commentLines(u, st)
	type rowTop struct{ line, y int }
	var tops []rowTop
	y := v.lineTop(st, first) - st.scrollY
	last := first
	for line := first; line < n && y < size.Y; line++ {
		last = line
		tops = append(tops, rowTop{line, y})
		text := st.buf.Line(line)
		runes := []rune(text)
		starts := st.rowStarts(line)
		lineH := len(starts) * v.cellH
		textCursor(gtx, image.Rect(st.gutterW, y, size.X, y+lineH))
		if caretLines[line] && st.focused {
			fillRectAt(gtx, image.Rect(edge, y, size.X, y+lineH), theme.Hover)
		}
		if commenting && line >= cmFirst && line <= cmLast {
			fillRectAt(gtx, image.Rect(edge, y, size.X, y+lineH), theme.Selected)
		}
		if flash && line >= st.flash.Start.Line && line <= st.flash.End.Line {
			fillRectAt(gtx, image.Rect(edge, y, size.X, y+lineH), theme.DiffAddSoft)
		}
		for level := 1; level < indentLevels(st.buf, line); level++ {
			x := textX + v.colX(level*cellsPerTab)
			if x >= edge && x < size.X {
				fillRectAt(gtx, image.Rect(x, y, x+1, y+lineH), theme.IndentGuide)
			}
		}
		eachCols := func(c0, c1 int, toEnd bool, box func(r image.Rectangle, a, b int)) {
			for ri, rs := range starts {
				re := len(runes)
				if ri+1 < len(starts) {
					re = starts[ri+1]
				}
				a, b := max(c0, rs), min(c1, re)
				if a > b || (a == b && !(toEnd && ri == len(starts)-1)) {
					continue
				}
				base := cellsBefore(text, rs) - st.rowIndent(line, ri)
				x0 := textX + v.colX(cellsBefore(text, a)-base)
				x1 := textX + v.colX(cellsBefore(text, b)-base)
				if toEnd && ri == len(starts)-1 && c1 >= re {
					x1 += v.cellW
				}
				ry := y + ri*v.cellH
				box(image.Rect(x0, ry, max(x1, x0+2), ry+v.cellH), a, b)
			}
		}
		fillCols := func(c0, c1 int, colour color.NRGBA, toEnd bool) {
			eachCols(c0, c1, toEnd, func(r image.Rectangle, _, _ int) { fillRectAt(gtx, r, colour) })
		}
		currentHere := -1
		for mi := firstMatch(st.matches, line); mi < len(st.matches) && st.matches[mi].r.Start.Line == line; mi++ {
			if mi == currentMatch {
				currentHere = mi
				continue
			}
			m := st.matches[mi].r
			eachCols(m.Start.Col, m.End.Col, false, func(r image.Rectangle, _, _ int) { u.findFill(gtx, r, false) })
		}
		for _, s := range st.sels {
			r := s.Range()
			if r.Empty() || line < r.Start.Line || line > r.End.Line {
				continue
			}
			c0, c1 := 0, len(runes)
			if line == r.Start.Line {
				c0 = r.Start.Col
			}
			if line == r.End.Line {
				c1 = r.End.Col
			}
			fillCols(c0, c1, theme.TextSelection, line != r.End.Line)
		}
		numColour := theme.TextFaint
		if caretLines[line] {
			numColour = theme.TextDim
		}
		if plusOn && line == plusLine {
			v.drawPlus(u, gtx, line, y)
		} else {
			num := strconv.Itoa(line + 1)
			nx := numRight - len(num)*v.cellW
			v.drawRun(u, gtx, f, nx, y, numColour, num)
		}
		v.drawVCSMark(gtx, st, line, y, lineH, edge)
		if mark := branch[line]; mark != 0 && !st.branchMissing && st.vcs.changeAt(line) < 0 {
			v.drawBranchMark(gtx, mark, numRight+gtx.Dp(branchMarkGap), y, lineH)
			bm := clip.Rect{Min: image.Pt(numRight, y), Max: image.Pt(numRight+gtx.Dp(branchMarkGap)+gtx.Dp(6), y+lineH)}.Push(gtx.Ops)
			semanticArea(gtx, fmt.Sprintf("editor:branch-mark:%d", line+1))
			bm.Pop()
		}
		if a, ok := arrows[line]; ok {
			v.drawArrow(gtx, st, a, numRight+gtx.Dp(gutterPad), y)
		}
		var spans []highlight.Span
		if line < len(allSpans) {
			spans = allSpans[line]
		}
		for ri, rs := range starts {
			re := len(runes)
			if ri+1 < len(starts) {
				re = starts[ri+1]
			}
			ry := y + ri*v.cellH
			stack := clip.Rect{Min: image.Pt(edge, ry), Max: image.Pt(size.X, ry+v.cellH)}.Push(gtx.Ops)
			v.drawLine(u, gtx, f, textX+v.colX(st.rowIndent(line, ri)), ry, string(runes[rs:re]), shiftSpans(spans, rs, re), edge, size.X)
			stack.Pop()
		}
		if currentHere >= 0 {
			m := st.matches[currentHere].r
			eachCols(m.Start.Col, m.End.Col, false, func(r image.Rectangle, a, b int) {
				stack := clip.Rect{Min: image.Pt(edge, r.Min.Y), Max: image.Pt(size.X, r.Max.Y)}.Push(gtx.Ops)
				u.findFill(gtx, r, true)
				v.ink, v.inked = theme.FindCurrentText, true
				v.drawLine(u, gtx, f, r.Min.X, r.Min.Y, string(runes[a:b]), shiftSpans(spans, a, b), edge, size.X)
				v.inked = false
				semanticArea(gtx, fmt.Sprintf("editor-find-current:%d", line+1))
				stack.Pop()
			})
		}
		if line == inlineLine {
			if blame, hash := v.inlineBlame(u, st, line, gtx.Now); blame != "" {
				last := len(starts) - 1
				ry := y + last*v.cellH
				end := st.rowIndent(line, last) + cellsBefore(text, len(runes)) - cellsBefore(text, starts[last])
				x := textX + v.colX(end+blameInlinePad)
				stack := clip.Rect{Min: image.Pt(edge, ry), Max: image.Pt(size.X, ry+v.cellH)}.Push(gtx.Ops)
				v.drawRun(u, gtx, f, x, ry, theme.TextFaint, blame)
				semanticArea(gtx, fmt.Sprintf("editor:inline-blame:%d:%s", line+1, hash))
				stack.Pop()
			}
		}
		y += lineH
		y += v.drawCards(u, gtx, st, wt, line, y, size.X)
	}
	if last == n-1 && y < size.Y {
		textCursor(gtx, image.Rect(st.gutterW, y, size.X, size.Y))
	}
	if st.focused {
		on := tick(gtx, 530*time.Millisecond, 2) == 0 || gtx.Now.Sub(st.lastInput) < 530*time.Millisecond
		block, underline := v.vimCursorShape(u, st)
		if on {
			for _, s := range st.sels {
				if s.Head.Line < first || s.Head.Line > last {
					continue
				}
				cx, cy := v.caretXY(st, s.Head)
				x, cy := textX+cx, cy-st.scrollY
				switch {
				case block:
					var spans []highlight.Span
					if s.Head.Line < len(allSpans) {
						spans = allSpans[s.Head.Line]
					}
					v.drawBlockCursor(u, gtx, st, f, s.Head, spans, textX, x, cy, edge, size.X)
				case underline:
					fillRectAt(gtx, image.Rect(x, cy+v.cellH-3, x+v.cellW, cy+v.cellH-1), theme.Accent)
				default:
					fillRectAt(gtx, image.Rect(x, cy+1, x+gtx.Dp(1.5), cy+v.cellH-1), theme.Accent)
				}
			}
		}
	}
	v.layoutStrip(u, gtx, st, wt, size)
	v.drawScrollbars(gtx, st, size)
	v.drawChangeMarks(gtx, st, size)
	v.drawFindMarks(gtx, st, size)
	v.layoutVimHints(u, gtx, st, size)
}

func (v *editorPane) drawBlockCursor(u *UI, gtx layout.Context, st *editorState, f fontFont, p buffer.Pos, spans []highlight.Span, textX, x, y, minX, maxX int) {
	runes := []rune(st.buf.Line(p.Line))
	w := v.cellW
	if p.Col < len(runes) && runes[p.Col] != '\t' {
		w = max(v.cellW, v.colX(cells(string(runes[p.Col]))))
	}
	r := image.Rect(x, y+1, x+w, y+v.cellH-1).Intersect(image.Rect(minX, y, maxX, y+v.cellH))
	if r.Empty() {
		return
	}
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	fillRectAt(gtx, r, theme.CursorBlock)
	row, start := st.rowOf(p.Line, p.Col)
	end := st.rowEnd(p.Line, row)
	v.ink, v.inked = theme.Text, true
	v.drawLine(u, gtx, f, textX+v.colX(st.rowIndent(p.Line, row)), y, string(runes[start:end]), shiftSpans(spans, start, end), minX, maxX)
	v.inked = false
}

func textCursor(gtx layout.Context, r image.Rectangle) {
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	pointer.CursorText.Add(gtx.Ops)
}

func (v *editorPane) drawRun(u *UI, gtx layout.Context, f fontFont, x, y int, c color.NRGBA, s string) {
	v.cols = appendRuneCols(v.cols[:0], s)
	labelRun(gtx, image.Pt(x, y), v.cols, v.cellW, v.cellH, s)
	baseline := y + (v.cellH-v.textH)/2 + v.ascent
	v.glyphRun.draw(gtx, u.th.Shaper, f, v.fontSize, c, s, v.cols, v.cellW, 0, u.stemTable(gtx, f, v.fontSize), image.Pt(x, baseline))
}

func (v *editorPane) drawLine(u *UI, gtx layout.Context, f fontFont, x0, y int, text string, spans []highlight.Span, minX, maxX int) {
	runes := []rune(text)
	col := 0
	pos := 0
	emit := func(from, to int, kind highlight.Kind, style highlight.Style) {
		if to <= from {
			return
		}
		colour := spanColour(kind, style)
		if v.inked {
			colour = v.ink
		}
		f := f
		if style != 0 {
			f = styledFont(f, u.editorFont(gtx, true), style)
		}
		piece := string(runes[from:to])
		v.segs = appendSegments(v.segs[:0], piece)
		for _, seg := range v.segs {
			x := x0 + v.colX(col)
			col += cells(seg)
			if x >= maxX {
				return
			}
			if x0+v.colX(col) < minX {
				continue
			}
			value := strings.ReplaceAll(seg, "\t", "    ")
			v.drawRun(u, gtx, f, x, y, colour, value)
			if style&highlight.Strike != 0 {
				sy := y + strikeY(v.cellH, v.textH, v.ascent)
				fillRectAt(gtx, image.Rect(x, sy, x0+v.colX(col), sy+max(gtx.Dp(1), 1)), colour)
			}
		}
	}
	for _, sp := range spans {
		if sp.Start > len(runes) {
			break
		}
		end := min(sp.End, len(runes))
		if sp.Start > pos {
			emit(pos, sp.Start, highlight.Plain, 0)
		}
		emit(max(sp.Start, pos), end, sp.Kind, sp.Style)
		pos = max(pos, end)
	}
	if pos < len(runes) {
		emit(pos, len(runes), highlight.Plain, 0)
	}
}

func styledFont(regular, bold font.Font, style highlight.Style) font.Font {
	f := regular
	if style&highlight.Bold != 0 {
		f = bold
	}
	if style&highlight.Italic != 0 {
		f.Style = font.Italic
	}
	return f
}

func strikeY(cellH, textH, ascent int) int {
	baseline := (cellH-textH)/2 + ascent
	return baseline - ascent*3/10
}

func spanColour(k highlight.Kind, style highlight.Style) color.NRGBA {
	if style&highlight.Strike != 0 {
		return theme.TextDim
	}
	return syntaxKindColour(k)
}

func (v *editorPane) vimCursorShape(u *UI, st *editorState) (block, underline bool) {
	if !u.vimOn() || st.vim.engine == nil {
		return false, false
	}
	switch st.vim.engine.Mode() {
	case vim.Insert, vim.CmdLine:
		return false, false
	case vim.CharPending:
		return false, true
	}
	return true, false
}

func (v *editorPane) drawArrow(gtx layout.Context, st *editorState, a lang.Arrow, x0, y int) {
	d := gtx.Dp(14)
	x := x0 + (gtx.Dp(gutterIcon)-d)/2
	cy := y + (v.cellH-d)/2
	fillEllipse(gtx, image.Rectangle{Min: image.Pt(x, cy), Max: image.Pt(x+d, cy+d)}, theme.Accent)
	c := theme.TextOnAccent
	mid := x + d/2
	top, bottom := cy+gtx.Dp(3), cy+d-gtx.Dp(3)
	w := max(gtx.Dp(1.5), 2)
	fillRectAt(gtx, image.Rect(mid-w/2, top, mid-w/2+w, bottom), c)
	for i := 0; i < 3; i++ {
		half := 3 - i
		if a.Down {
			fillRectAt(gtx, image.Rect(mid-half, bottom-1-i, mid+half+1, bottom-i), c)
		} else {
			fillRectAt(gtx, image.Rect(mid-half, top+i, mid+half+1, top+i+1), c)
		}
	}
}

const indentScan = 200

func indentOf(text string) (levels int, blank bool) {
	used := 0
	for _, r := range text {
		switch r {
		case '\t':
			used += cellsPerTab - used%cellsPerTab
		case ' ':
			used++
		default:
			return used / cellsPerTab, false
		}
	}
	return 0, true
}

func indentLevels(buf *buffer.Buffer, line int) int {
	if l, blank := indentOf(buf.Line(line)); !blank {
		return l
	}
	around := func(step int) int {
		for i, n := line+step, 0; i >= 0 && i < buf.LineCount() && n < indentScan; i, n = i+step, n+1 {
			if l, blank := indentOf(buf.Line(i)); !blank {
				return l
			}
		}
		return 0
	}
	return min(around(-1), around(1))
}

func n0(st *editorState) int { return st.buf.LineCount() }

func shiftSpans(spans []highlight.Span, from, to int) []highlight.Span {
	if from == 0 && (len(spans) == 0 || spans[len(spans)-1].End <= to) {
		return spans
	}
	var out []highlight.Span
	for _, sp := range spans {
		if sp.End <= from || sp.Start >= to {
			continue
		}
		out = append(out, highlight.Span{Start: max(sp.Start, from) - from, End: min(sp.End, to) - from, Kind: sp.Kind, Style: sp.Style})
	}
	return out
}

func syntaxKindColour(k highlight.Kind) color.NRGBA {
	switch k {
	case highlight.Keyword, highlight.Preproc:
		return theme.SyntaxKeyword
	case highlight.String, highlight.Escape:
		return theme.SyntaxString
	case highlight.Comment:
		return theme.SyntaxComment
	case highlight.Number, highlight.Constant:
		return theme.SyntaxNumber
	case highlight.Function, highlight.Builtin:
		return theme.SyntaxFunction
	case highlight.Type, highlight.Tag, highlight.Heading:
		return theme.SyntaxType
	case highlight.Attribute:
		return theme.SyntaxNumber
	case highlight.Inserted:
		return theme.PROpen
	case highlight.Deleted:
		return theme.Danger
	case highlight.Marker:
		return theme.TextFaint
	case highlight.Done:
		return theme.TextDim
	}
	return theme.SyntaxText
}

func (v *editorPane) editorBars(gtx layout.Context, st *editorState, size image.Point) (vt, ht image.Rectangle, vs, ve, hs, he float32) {
	grab := gtx.Dp(12)
	total := st.rowsBefore(st.buf.LineCount())*v.cellH + st.totalExtra() + v.cellH
	if total > size.Y {
		vt = image.Rect(size.X-grab, 0, size.X, size.Y)
		vs, ve = float32(st.scrollY)/float32(total), float32(st.scrollY+size.Y)/float32(total)
	}
	textW := size.X - st.gutterW
	width := v.colX(st.maxLineCells()) + v.cellW*2
	if width > textW && textW > 0 && st.wrap.width == 0 {
		ht = image.Rect(st.gutterW, size.Y-grab, size.X, size.Y)
		hs, he = float32(st.scrollX)/float32(width), float32(st.scrollX+textW)/float32(width)
	}
	return
}

func (v *editorPane) dragScrollbars(gtx layout.Context, st *editorState, size image.Point) {
	vt, ht, vs, ve, hs, he := v.editorBars(gtx, st, size)
	if !vt.Empty() {
		total := st.rowsBefore(st.buf.LineCount())*v.cellH + st.totalExtra() + v.cellH
		st.scrollY += int(scrollbarDelta(gtx, &st.vbar, layout.Vertical, vt, vs, ve) * float32(total))
	}
	if !ht.Empty() {
		width := v.colX(st.maxLineCells()) + v.cellW*2
		st.scrollX += int(scrollbarDelta(gtx, &st.hbar, layout.Horizontal, ht, hs, he) * float32(width))
	}
	v.clampScroll(st)
}

func (v *editorPane) drawScrollbars(gtx layout.Context, st *editorState, size image.Point) {
	vt, ht, vs, ve, hs, he := v.editorBars(gtx, st, size)
	layoutScrollbar(gtx, &st.hbar, layout.Horizontal, ht, hs, he)
	layoutScrollbar(gtx, &st.vbar, layout.Vertical, vt, vs, ve)
}

func (v *editorPane) drawFindMarks(gtx layout.Context, st *editorState, size image.Point) {
	findTicks(gtx, size, len(st.matches), st.currentMatch(), max(st.buf.LineCount(), 1), func(i int) int {
		return st.matches[i].r.Start.Line
	})
}

func (st *editorState) currentMatch() int {
	if !st.find.open || st.find.cur >= len(st.matches) {
		return -1
	}
	return st.find.cur
}

func firstMatch(matches []editorMatch, line int) int {
	return sort.Search(len(matches), func(i int) bool { return matches[i].r.Start.Line >= line })
}

type stripAction struct {
	id      string
	label   string
	primary bool
	tip     string
	do      func()
	chord   string
	busy    bool
	keeps   bool
}

func (u *UI) stripBar(gtx layout.Context, id string, accent color.NRGBA, text string, actions []stripAction) layout.Dimensions {
	return u.stripBarLit(gtx, id, accent, text, actions, false)
}

func (u *UI) stripBarLit(gtx layout.Context, id string, accent color.NRGBA, text string, actions []stripAction, lit bool) layout.Dimensions {
	for i := range actions {
		btn := u.stripButton(id, actions[i].id)
		if btn.Clicked(gtx) {
			actions[i].do()
		}
	}
	return u.area(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				bg, bar := theme.SurfaceRaised, gtx.Dp(3)
				if lit {
					bg, bar = theme.Mix(theme.SurfaceRaised, accent, 0.22), gtx.Dp(6)
				}
				fillRect(gtx, gtx.Constraints.Min, bg)
				fillRectAt(gtx, image.Rect(0, 0, bar, gtx.Constraints.Min.Y), accent)
				fillRectAt(gtx, image.Rect(0, gtx.Constraints.Min.Y-1, gtx.Constraints.Min.X, gtx.Constraints.Min.Y), theme.Border)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.Pad + 4, Right: theme.Pad, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					children := []layout.FlexChild{
						layout.Flexed(1, u.label(theme.FontUI, theme.TextSize, theme.Text, text).Layout),
					}
					for i := range actions {
						a := actions[i]
						btn := u.stripButton(id, a.id)
						children = append(children, hspace(theme.Pad), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							draw := func(gtx layout.Context) layout.Dimensions { return u.button(gtx, btn, a.id, a.label, a.primary) }
							if a.tip == "" {
								return draw(gtx)
							}
							return u.tipped(gtx, "tooltip:"+a.id, a.tip, draw)
						}))
					}
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
				})
			},
		)
	})(gtx)
}

func (u *UI) stripButton(strip, id string) *widget.Clickable {
	if u.stripBtns == nil {
		u.stripBtns = map[string]*widget.Clickable{}
	}
	key := strip + "/" + id
	b, ok := u.stripBtns[key]
	if !ok {
		b = &widget.Clickable{}
		u.stripBtns[key] = b
	}
	return b
}
