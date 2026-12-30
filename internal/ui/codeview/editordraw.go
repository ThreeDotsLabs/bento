package codeview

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
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/editor/highlight"
	"github.com/ThreeDotsLabs/bento/internal/lang"
	"github.com/ThreeDotsLabs/bento/internal/ui/findview"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/vim"
)

type imagePoint = image.Point

const gutterPad unit.Dp = 10

const (
	gutterIcon unit.Dp = 16
	textInset  unit.Dp = 8
)

func (v *EditorPane) Measure(u *CodeView, gtx layout.Context) {
	size, family, weight := u.EditorFontSize(), u.State().Settings.TerminalFont, u.EditorWeight()
	if v.CellH != 0 && v.fontSize == size && v.fontFamily == family && v.fontWeight == weight && v.metric == gtx.Metric {
		return
	}
	v.fontSize, v.fontFamily, v.fontWeight, v.metric = size, family, weight, gtx.Metric
	var ops op.Ops
	m := layout.Context{Ops: &ops, Constraints: layout.Constraints{Max: image.Pt(1000, 1000)}, Metric: gtx.Metric}
	dims := u.Label(u.EditorFont(gtx, false), size, theme.Text, "M").Layout(m)
	v.CellW = u.CellWidth(gtx, u.EditorFont(gtx, false), size)
	v.CellH = int(float32(dims.Size.Y)*1.2 + 0.5)
	v.textH, v.ascent = dims.Size.Y, dims.Size.Y-dims.Baseline
}

func (v *EditorPane) ColX(col int) int { return col * v.CellW }

func CellsBefore(line string, col int) int {
	cellsSoFar, i := 0, 0
	for text := line; text != "" && i < col; {
		glyph, w, rest := uiview.Cluster(text)
		cellsSoFar += w
		i += utf8.RuneCountInString(glyph)
		text = rest
	}
	return cellsSoFar
}

func RuneAtCells(line string, target int) int {
	col, cellsSoFar := 0, 0
	for text := line; text != ""; {
		glyph, w, rest := uiview.Cluster(text)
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

func (v *EditorPane) drawBranchMark(gtx layout.Context, mark buffer.LineMark, x, y, lineH int) {
	w := gtx.Dp(3)
	switch mark {
	case buffer.LineAdded:
		kit.FillRectAt(gtx, image.Rect(x, y, x+w, y+lineH), theme.TreeAdded)
	case buffer.LineModified:
		kit.FillRectAt(gtx, image.Rect(x, y, x+w, y+lineH), theme.TreeModified)
	case buffer.LineDeleted:
		kit.FillRectAt(gtx, image.Rect(x, y-gtx.Dp(1), x+gtx.Dp(6), y+gtx.Dp(2)), theme.TextDim)
	}
}

func (v *EditorPane) gutterWidth(gtx layout.Context, st *EditorState) int {
	digits := max(len(strconv.Itoa(st.Buf.LineCount())), 3)
	return gtx.Dp(theme.PadSmall)*2 + digits*v.CellW + gtx.Dp(gutterPad) + gtx.Dp(gutterIcon) + gtx.Dp(textInset)
}

func (v *EditorPane) gutterEdge(gtx layout.Context, st *EditorState) int {
	return st.GutterW - gtx.Dp(textInset)
}

func (v *EditorPane) posAt(st *EditorState, pt image.Point) buffer.Pos {
	if v.CellH == 0 || st.Buf == nil {
		return buffer.Pos{}
	}
	line := v.lineAt(st, pt.Y+st.ScrollY)
	top := v.LineTop(st, line) - st.ScrollY
	if pt.Y >= top+v.lineHeight(st, line) {
		return buffer.Pos{Line: line, Col: st.Buf.LineLen(line)}
	}
	starts := st.RowStarts(line)
	row := min(max((pt.Y-top)/v.CellH, 0), len(starts)-1)
	text := st.Buf.Line(line)
	x := pt.X - st.GutterW + st.ScrollX - v.ColX(st.RowIndent(line, row))
	if x < 0 {
		return buffer.Pos{Line: line, Col: starts[row]}
	}
	cell := float32(max(v.CellW, 1))
	rowCells := CellsBefore(text, starts[row])
	col := RuneAtCells(text, rowCells+int(float32(x)/cell+0.5))
	if row+1 < len(starts) {
		col = min(col, starts[row+1])
	}
	return buffer.Pos{Line: line, Col: col}
}

func (st *EditorState) maxLineCells() int {
	if st.widthVer == st.Buf.Version() && st.width > 0 {
		return st.width
	}
	w := 0
	for i := range st.Buf.LineCount() {
		if c := uiview.Cells(st.Buf.Line(i)); c > w {
			w = c
		}
	}
	st.width, st.widthVer = w, st.Buf.Version()
	return w
}

func (v *EditorPane) clampScroll(st *EditorState) {
	if st.Buf == nil || v.CellH == 0 {
		return
	}
	maxY := max(0, st.rowsBefore(st.Buf.LineCount())*v.CellH+st.totalExtra()-st.viewH+v.CellH)
	st.ScrollY = min(max(st.ScrollY, 0), maxY)
	textW := st.viewW - st.GutterW
	maxX := max(0, v.ColX(st.maxLineCells())+v.CellW*2-textW)
	if st.wrap.width > 0 {
		maxX = 0
	}
	st.ScrollX = min(max(st.ScrollX, 0), maxX)
}

func (st *EditorState) revealCaret(v *EditorPane, gtx layout.Context, centre bool) {
	if st.Buf == nil || v.CellH == 0 || st.viewH == 0 {
		st.PendingReveal, st.PendingCentre = true, centre
		return
	}
	st.PendingReveal = false
	c := st.Caret()
	x, y := v.caretXY(st, c)
	if centre {
		st.ScrollY = y - st.viewH/2
	} else if y < st.ScrollY {
		st.ScrollY = y
	} else if y+v.CellH > st.ScrollY+st.viewH {
		st.ScrollY = y + v.CellH - st.viewH
	}
	textW := st.viewW - st.GutterW
	if x < st.ScrollX {
		st.ScrollX = max(0, x-v.CellW*4)
	} else if x+v.CellW > st.ScrollX+textW {
		st.ScrollX = x + v.CellW*4 - textW
	}
	v.clampScroll(st)
}

func (v *EditorPane) draw(u *CodeView, gtx layout.Context, st *EditorState, wt core.Worktree) {
	size := gtx.Constraints.Max
	st.viewW, st.viewH = size.X, size.Y
	st.GutterW = v.gutterWidth(gtx, st)
	v.wrapLayout(u, st)
	if st.PendingReveal {
		st.revealCaret(v, gtx, st.PendingCentre)
	}
	v.clampScroll(st)
	v.dragScrollbars(gtx, st, size)
	v.updateVCS(u, st)
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &st.Tag)
	kit.SemanticArea(gtx, "editor:text")
	wrapState := "off"
	if st.wrap.width > 0 {
		wrapState = "on"
	}
	wc := clip.Rect{Max: image.Pt(1, 1)}.Push(gtx.Ops)
	kit.SemanticArea(gtx, "editor:wrap:"+wrapState)
	wc.Pop()
	kit.Fill(gtx, theme.Bg)
	edge := v.gutterEdge(gtx, st)
	kit.FillRectAt(gtx, image.Rect(0, 0, edge, size.Y), kit.PaneColumnFill())
	digits := max(len(strconv.Itoa(n0(st))), 3)
	numRight := gtx.Dp(theme.PadSmall) + digits*v.CellW

	n := st.Buf.LineCount()
	first := v.lineAt(st, st.ScrollY)
	caretLines := map[int]bool{}
	for _, s := range st.Sels {
		caretLines[s.Head.Line] = true
	}
	flash := !st.FlashUntil.IsZero() && gtx.Now.Before(st.FlashUntil)
	if flash {
		u.WakeAt(st.FlashUntil)
	}
	f := u.EditorFont(gtx, false)
	textX := st.GutterW - st.ScrollX
	arrows := v.arrows(u, st)
	v.readProblems(u, st)
	v.marksWidth = gtx.Dp(gutterIcon) + gtx.Dp(textInset)
	branch := st.BranchMarks
	allSpans := v.semanticSpans(u, st)
	inlineLine := v.inlineBlameLine(u, st)
	if c := &u.ReviewRef().Composer; !c.Open || c.Pane != st.paneID {
		st.composerSeen = false
	}
	plusLine, plusOn := v.plusLine(u, st)
	currentMatch := st.currentMatch()
	cmFirst, cmLast, commenting := v.commentLines(u, st)
	type rowTop struct{ line, y int }
	var tops []rowTop
	y := v.LineTop(st, first) - st.ScrollY
	last := first
	for line := first; line < n && y < size.Y; line++ {
		last = line
		tops = append(tops, rowTop{line, y})
		text := st.Buf.Line(line)
		runes := []rune(text)
		starts := st.RowStarts(line)
		lineH := len(starts) * v.CellH
		textCursor(gtx, image.Rect(st.GutterW, y, size.X, y+lineH))
		if caretLines[line] && st.Focused {
			kit.FillRectAt(gtx, image.Rect(edge, y, size.X, y+lineH), theme.Hover)
		}
		if commenting && line >= cmFirst && line <= cmLast {
			kit.FillRectAt(gtx, image.Rect(edge, y, size.X, y+lineH), theme.Selected)
		}
		if flash && line >= st.Flash.Start.Line && line <= st.Flash.End.Line {
			kit.FillRectAt(gtx, image.Rect(edge, y, size.X, y+lineH), theme.DiffAddSoft)
		}
		for level := 1; level < IndentLevels(st.Buf, line); level++ {
			x := textX + v.ColX(level*uiview.CellsPerTab)
			if x >= edge && x < size.X {
				kit.FillRectAt(gtx, image.Rect(x, y, x+1, y+lineH), theme.IndentGuide)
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
				base := CellsBefore(text, rs) - st.RowIndent(line, ri)
				x0 := textX + v.ColX(CellsBefore(text, a)-base)
				x1 := textX + v.ColX(CellsBefore(text, b)-base)
				if toEnd && ri == len(starts)-1 && c1 >= re {
					x1 += v.CellW
				}
				ry := y + ri*v.CellH
				box(image.Rect(x0, ry, max(x1, x0+2), ry+v.CellH), a, b)
			}
		}
		fillCols := func(c0, c1 int, colour color.NRGBA, toEnd bool) {
			eachCols(c0, c1, toEnd, func(r image.Rectangle, _, _ int) { kit.FillRectAt(gtx, r, colour) })
		}
		currentHere := -1
		for mi := firstMatch(st.Matches, line); mi < len(st.Matches) && st.Matches[mi].r.Start.Line == line; mi++ {
			if mi == currentMatch {
				currentHere = mi
				continue
			}
			m := st.Matches[mi].r
			eachCols(m.Start.Col, m.End.Col, false, func(r image.Rectangle, _, _ int) { u.FindFill(gtx, r, false) })
		}
		for _, s := range st.Sels {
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
			nx := numRight - len(num)*v.CellW
			v.drawRun(u, gtx, f, nx, y, numColour, num)
		}
		v.drawVCSMark(gtx, st, line, y, lineH, edge)
		if mark := branch[line]; mark != 0 && !st.branchMissing && st.vcs.changeAt(line) < 0 {
			v.drawBranchMark(gtx, mark, numRight+gtx.Dp(branchMarkGap), y, lineH)
			bm := clip.Rect{Min: image.Pt(numRight, y), Max: image.Pt(numRight+gtx.Dp(branchMarkGap)+gtx.Dp(6), y+lineH)}.Push(gtx.Ops)
			kit.SemanticArea(gtx, fmt.Sprintf("editor:branch-mark:%d", line+1))
			bm.Pop()
		}
		a, marked := arrows[line]
		if marked {
			v.drawArrow(gtx, st, a, numRight+gtx.Dp(gutterPad), y)
		}
		if list := st.problems[line]; len(list) > 0 {
			v.drawProblemMark(gtx, list, line, numRight+gtx.Dp(gutterPad), y, marked)
			for i := len(list) - 1; i >= 0; i-- {
				from, to := problemCols(list[i], runes)
				eachCols(from, to, to > len(runes), func(r image.Rectangle, _, _ int) {
					if r.Max.X > edge && r.Min.X < size.X {
						r.Min.X = max(r.Min.X, edge)
						drawWave(gtx, r, ProblemColour(list[i].Severity))
					}
				})
			}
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
			ry := y + ri*v.CellH
			stack := clip.Rect{Min: image.Pt(edge, ry), Max: image.Pt(size.X, ry+v.CellH)}.Push(gtx.Ops)
			v.DrawLine(u, gtx, f, textX+v.ColX(st.RowIndent(line, ri)), ry, string(runes[rs:re]), shiftSpans(spans, rs, re), edge, size.X)
			stack.Pop()
		}
		if currentHere >= 0 {
			m := st.Matches[currentHere].r
			eachCols(m.Start.Col, m.End.Col, false, func(r image.Rectangle, a, b int) {
				stack := clip.Rect{Min: image.Pt(edge, r.Min.Y), Max: image.Pt(size.X, r.Max.Y)}.Push(gtx.Ops)
				u.FindFill(gtx, r, true)
				v.Ink, v.Inked = theme.FindCurrentText, true
				v.DrawLine(u, gtx, f, r.Min.X, r.Min.Y, string(runes[a:b]), shiftSpans(spans, a, b), edge, size.X)
				v.Inked = false
				kit.SemanticArea(gtx, fmt.Sprintf("editor-find-current:%d", line+1))
				stack.Pop()
			})
		}
		if line == inlineLine {
			if blame, hash := v.inlineBlame(u, st, line, gtx.Now); blame != "" {
				last := len(starts) - 1
				ry := y + last*v.CellH
				end := st.RowIndent(line, last) + CellsBefore(text, len(runes)) - CellsBefore(text, starts[last])
				x := textX + v.ColX(end+blameInlinePad)
				stack := clip.Rect{Min: image.Pt(edge, ry), Max: image.Pt(size.X, ry+v.CellH)}.Push(gtx.Ops)
				v.drawRun(u, gtx, f, x, ry, theme.TextFaint, blame)
				kit.SemanticArea(gtx, fmt.Sprintf("editor:inline-blame:%d:%s", line+1, hash))
				stack.Pop()
			}
		}
		y += lineH
		y += v.drawCards(u, gtx, st, wt, line, y, size.X)
	}
	if last == n-1 && y < size.Y {
		textCursor(gtx, image.Rect(st.GutterW, y, size.X, size.Y))
	}
	if st.Focused {
		on := kit.Tick(gtx, 530*time.Millisecond, 2) == 0 || gtx.Now.Sub(st.lastInput) < 530*time.Millisecond
		block, underline := v.vimCursorShape(u, st)
		if on {
			for _, s := range st.Sels {
				if s.Head.Line < first || s.Head.Line > last {
					continue
				}
				cx, cy := v.caretXY(st, s.Head)
				x, cy := textX+cx, cy-st.ScrollY
				switch {
				case block:
					var spans []highlight.Span
					if s.Head.Line < len(allSpans) {
						spans = allSpans[s.Head.Line]
					}
					v.DrawBlockCursor(u, gtx, st, f, s.Head, spans, textX, x, cy, edge, size.X)
				case underline:
					kit.FillRectAt(gtx, image.Rect(x, cy+v.CellH-3, x+v.CellW, cy+v.CellH-1), theme.Accent)
				default:
					kit.FillRectAt(gtx, image.Rect(x, cy+1, x+gtx.Dp(1.5), cy+v.CellH-1), theme.Accent)
				}
			}
		}
	}
	v.imeLayout(u, gtx, st, f, textX, first, last, edge, size.X)
	v.layoutStrip(u, gtx, st, wt, size)
	v.drawScrollbars(gtx, st, size)
	v.drawChangeMarks(gtx, st, size)
	v.drawFindMarks(gtx, st, size)
	v.layoutVimHints(u, gtx, st, size)
	v.drawHint(u, gtx, st, size)
	v.drawPointerPopup(u, gtx, st, wt, size)
	v.drawWait(u, gtx, st, size)
}

func (v *EditorPane) DrawBlockCursor(u *CodeView, gtx layout.Context, st *EditorState, f fontFont, p buffer.Pos, spans []highlight.Span, textX, x, y, minX, maxX int) {
	runes := []rune(st.Buf.Line(p.Line))
	w := v.CellW
	if p.Col < len(runes) && runes[p.Col] != '\t' {
		w = max(v.CellW, v.ColX(uiview.Cells(string(runes[p.Col]))))
	}
	r := image.Rect(x, y+1, x+w, y+v.CellH-1).Intersect(image.Rect(minX, y, maxX, y+v.CellH))
	if r.Empty() {
		return
	}
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	kit.FillRectAt(gtx, r, theme.CursorBlock)
	row, start := st.rowOf(p.Line, p.Col)
	end := st.rowEnd(p.Line, row)
	v.Ink, v.Inked = theme.Text, true
	v.DrawLine(u, gtx, f, textX+v.ColX(st.RowIndent(p.Line, row)), y, string(runes[start:end]), shiftSpans(spans, start, end), minX, maxX)
	v.Inked = false
}

func textCursor(gtx layout.Context, r image.Rectangle) {
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	pointer.CursorText.Add(gtx.Ops)
}

func (v *EditorPane) drawRun(u *CodeView, gtx layout.Context, f fontFont, x, y int, c color.NRGBA, s string) {
	v.cols = uiview.AppendRuneCols(v.cols[:0], s)
	uiview.LabelRun(gtx, image.Pt(x, y), v.cols, v.CellW, v.CellH, s)
	baseline := y + (v.CellH-v.textH)/2 + v.ascent
	v.glyphRun.Draw(gtx, u.Th.Shaper, f, v.fontSize, c, s, v.cols, v.CellW, 0, u.StemTable(gtx, f, v.fontSize), image.Pt(x, baseline))
}

func (v *EditorPane) DrawLine(u *CodeView, gtx layout.Context, f fontFont, x0, y int, text string, spans []highlight.Span, minX, maxX int) {
	runes := []rune(text)
	col := 0
	pos := 0
	emit := func(from, to int, kind highlight.Kind, style highlight.Style) {
		if to <= from {
			return
		}
		colour := spanColour(kind, style)
		if v.Inked {
			colour = v.Ink
		}
		f := f
		if style != 0 {
			f = styledFont(f, u.EditorFont(gtx, true), style)
		}
		piece := string(runes[from:to])
		v.segs = uiview.AppendSegments(v.segs[:0], piece)
		for _, seg := range v.segs {
			x := x0 + v.ColX(col)
			col += uiview.Cells(seg)
			if x >= maxX {
				return
			}
			if x0+v.ColX(col) < minX {
				continue
			}
			value := strings.ReplaceAll(seg, "\t", "    ")
			v.drawRun(u, gtx, f, x, y, colour, value)
			if style&highlight.Strike != 0 {
				sy := y + strikeY(v.CellH, v.textH, v.ascent)
				kit.FillRectAt(gtx, image.Rect(x, sy, x0+v.ColX(col), sy+max(gtx.Dp(1), 1)), colour)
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
	return SyntaxKindColour(k)
}

func (v *EditorPane) vimCursorShape(u *CodeView, st *EditorState) (block, underline bool) {
	if !u.VimOn() || st.vim.engine == nil {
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

func (v *EditorPane) drawArrow(gtx layout.Context, st *EditorState, a lang.Arrow, x0, y int) {
	d := gtx.Dp(14)
	x := x0 + (gtx.Dp(gutterIcon)-d)/2
	cy := y + (v.CellH-d)/2
	kit.FillEllipse(gtx, image.Rectangle{Min: image.Pt(x, cy), Max: image.Pt(x+d, cy+d)}, theme.Accent)
	c := theme.TextOnAccent
	mid := x + d/2
	top, bottom := cy+gtx.Dp(3), cy+d-gtx.Dp(3)
	w := max(gtx.Dp(1.5), 2)
	kit.FillRectAt(gtx, image.Rect(mid-w/2, top, mid-w/2+w, bottom), c)
	for i := 0; i < 3; i++ {
		half := 3 - i
		if a.Down {
			kit.FillRectAt(gtx, image.Rect(mid-half, bottom-1-i, mid+half+1, bottom-i), c)
		} else {
			kit.FillRectAt(gtx, image.Rect(mid-half, top+i, mid+half+1, top+i+1), c)
		}
	}
}

const indentScan = 200

func indentOf(text string) (levels int, blank bool) {
	used := 0
	for _, r := range text {
		switch r {
		case '\t':
			used += uiview.CellsPerTab - used%uiview.CellsPerTab
		case ' ':
			used++
		default:
			return used / uiview.CellsPerTab, false
		}
	}
	return 0, true
}

func IndentLevels(buf *buffer.Buffer, line int) int {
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

func n0(st *EditorState) int { return st.Buf.LineCount() }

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

func SyntaxKindColour(k highlight.Kind) color.NRGBA {
	switch k {
	case highlight.Namespace:
		return theme.SyntaxNamespace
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

func PopupKindColour(k highlight.Kind) color.NRGBA {
	if k == highlight.Comment {
		return theme.TextDim
	}
	return SyntaxKindColour(k)
}

func (v *EditorPane) editorBars(gtx layout.Context, st *EditorState, size image.Point) (vt, ht image.Rectangle, vs, ve, hs, he float32) {
	grab := gtx.Dp(12)
	total := st.rowsBefore(st.Buf.LineCount())*v.CellH + st.totalExtra() + v.CellH
	if total > size.Y {
		vt = image.Rect(size.X-grab, 0, size.X, size.Y)
		vs, ve = float32(st.ScrollY)/float32(total), float32(st.ScrollY+size.Y)/float32(total)
	}
	textW := size.X - st.GutterW
	width := v.ColX(st.maxLineCells()) + v.CellW*2
	if width > textW && textW > 0 && st.wrap.width == 0 {
		ht = image.Rect(st.GutterW, size.Y-grab, size.X, size.Y)
		hs, he = float32(st.ScrollX)/float32(width), float32(st.ScrollX+textW)/float32(width)
	}
	return
}

func (v *EditorPane) dragScrollbars(gtx layout.Context, st *EditorState, size image.Point) {
	vt, ht, vs, ve, hs, he := v.editorBars(gtx, st, size)
	if !vt.Empty() {
		total := st.rowsBefore(st.Buf.LineCount())*v.CellH + st.totalExtra() + v.CellH
		st.ScrollY += int(uiview.ScrollbarDelta(gtx, &st.vbar, layout.Vertical, vt, vs, ve) * float32(total))
	}
	if !ht.Empty() {
		width := v.ColX(st.maxLineCells()) + v.CellW*2
		st.ScrollX += int(uiview.ScrollbarDelta(gtx, &st.hbar, layout.Horizontal, ht, hs, he) * float32(width))
	}
	v.clampScroll(st)
}

func (v *EditorPane) drawScrollbars(gtx layout.Context, st *EditorState, size image.Point) {
	vt, ht, vs, ve, hs, he := v.editorBars(gtx, st, size)
	uiview.LayoutScrollbar(gtx, &st.hbar, layout.Horizontal, ht, hs, he)
	uiview.LayoutScrollbar(gtx, &st.vbar, layout.Vertical, vt, vs, ve)
}

func (v *EditorPane) drawFindMarks(gtx layout.Context, st *EditorState, size image.Point) {
	findview.FindTicks(gtx, size, len(st.Matches), st.currentMatch(), max(st.Buf.LineCount(), 1), func(i int) int {
		return st.Matches[i].r.Start.Line
	})
}

func (st *EditorState) currentMatch() int {
	if !st.Find.Open || st.Find.Cur >= len(st.Matches) {
		return -1
	}
	return st.Find.Cur
}

func firstMatch(matches []editorMatch, line int) int {
	return sort.Search(len(matches), func(i int) bool { return matches[i].r.Start.Line >= line })
}

func (u *CodeView) stripBar(gtx layout.Context, id string, accent color.NRGBA, text string, actions []uiview.StripAction) layout.Dimensions {
	return u.stripBarLit(gtx, id, accent, text, actions, false)
}

func (u *CodeView) stripBarLit(gtx layout.Context, id string, accent color.NRGBA, text string, actions []uiview.StripAction, lit bool) layout.Dimensions {
	return u.stripBarLines(gtx, id, accent, text, actions, lit, 1)
}

func (u *CodeView) stripBarLines(gtx layout.Context, id string, accent color.NRGBA, text string, actions []uiview.StripAction, lit bool, lines int) layout.Dimensions {
	for i := range actions {
		btn := u.StripButton(id, actions[i].Id)
		if btn.Clicked(gtx) && actions[i].Off == "" && !actions[i].Busy {
			actions[i].Do()
		}
	}
	return u.Area(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				bg, bar := theme.SurfaceRaised, gtx.Dp(3)
				if lit {
					bg, bar = theme.Mix(theme.SurfaceRaised, accent, 0.22), gtx.Dp(6)
				}
				kit.FillRect(gtx, gtx.Constraints.Min, bg)
				kit.FillRectAt(gtx, image.Rect(0, 0, bar, gtx.Constraints.Min.Y), accent)
				kit.FillRectAt(gtx, image.Rect(0, gtx.Constraints.Min.Y-1, gtx.Constraints.Min.X, gtx.Constraints.Min.Y), theme.Border)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.Pad + 4, Right: theme.Pad, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					children := []layout.FlexChild{
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							l := u.Label(theme.FontUI, theme.TextSize, theme.Text, text)
							l.MaxLines = lines
							return l.Layout(gtx)
						}),
					}
					for i := range actions {
						a := actions[i]
						btn := u.For(u.StripButton(id, a.Id), a.Of)
						children = append(children, kit.Hspace(theme.Pad), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							draw := func(gtx layout.Context) layout.Dimensions { return u.Button(gtx, btn, a.Id, a.Label, a.Primary) }
							switch {
							case a.Off != "":
								return u.DisabledButton(gtx, a.Id, a.Label, a.Off)
							case a.Busy:
								draw = func(gtx layout.Context) layout.Dimensions {
									return u.BusyButton(gtx, btn, a.Id, a.Label, a.Primary, true)
								}
							}
							if a.Tip == "" {
								return draw(gtx)
							}
							return u.Tipped(gtx, "tooltip:"+a.Id, a.Tip, draw)
						}))
					}
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
				})
			},
		)
	})(gtx)
}

func (u *CodeView) StripButton(strip, id string) *kit.ActionClick {
	if u.StripBtns == nil {
		u.StripBtns = map[string]*kit.ActionClick{}
	}
	key := strip + "/" + id
	b, ok := u.StripBtns[key]
	if !ok {
		b = &kit.ActionClick{}
		u.StripBtns[key] = b
	}
	return b
}

func (u *CodeView) CodeInk(k highlight.Kind) color.NRGBA { return SyntaxKindColour(k) }
