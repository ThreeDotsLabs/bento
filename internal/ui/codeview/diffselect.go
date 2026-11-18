package codeview

import (
	"image"
	"strings"
	"time"
	"unicode"

	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type textPos struct{ row, col int }

func (p textPos) before(q textPos) bool {
	return p.row < q.row || p.row == q.row && p.col < q.col
}

type textSelection struct {
	On        bool
	dragging  bool
	side      core.ThreadSide
	a, b      textPos
	clicks    int
	lastPress time.Time
	lastRow   int
}

func (s textSelection) span() (from, to textPos) {
	if s.b.before(s.a) {
		return s.b, s.a
	}
	return s.a, s.b
}

func (v *DiffPane) colAt(text string, x float32) int {
	if x <= 0 {
		return 0
	}
	cell := float32(max(v.CellW, 1))
	target := int(x/cell + 0.5)
	col, cellsSoFar := 0, 0
	for _, r := range text {
		w := 1
		if r == '\t' {
			w = 4
		}
		if cellsSoFar+w/2 >= target {
			return col
		}
		cellsSoFar += w
		col++
	}
	return col
}

func (v *DiffPane) pressText(i int, side core.ThreadSide, l *gitdiff.Line, x float32, now time.Time) {
	col := v.colAt(l.Text, x)
	s := &v.TextSel
	if now.Sub(s.lastPress) < 400*time.Millisecond && s.lastRow == i && s.side == side {
		s.clicks++
	} else {
		s.clicks = 1
	}
	s.lastPress, s.lastRow = now, i
	r := []rune(l.Text)
	switch s.clicks {
	case 1:
		*s = textSelection{On: false, dragging: true, side: side, a: textPos{i, col}, b: textPos{i, col}, clicks: 1, lastPress: now, lastRow: i}
	case 2:
		from, to := col, col
		isWord := func(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }
		for from > 0 && from <= len(r) && isWord(r[from-1]) {
			from--
		}
		for to < len(r) && isWord(r[to]) {
			to++
		}
		s.On, s.dragging, s.a, s.b = true, false, textPos{i, from}, textPos{i, to}
	default:
		s.On, s.dragging, s.a, s.b = true, false, textPos{i, 0}, textPos{i, len(r)}
	}
}

func (v *DiffPane) dragText(row int, x float32) {
	s := &v.TextSel
	if !s.dragging {
		return
	}
	row = min(max(row, 0), len(v.Rows)-1)
	l, _ := v.Rows[row].LineOn(s.side, v.Unified)
	if l == nil {
		return
	}
	s.b = textPos{row, v.colAt(l.Text, x)}
	s.On = s.a != s.b
}

func (v *DiffPane) selectedCols(i int, side core.ThreadSide, l *gitdiff.Line) (from, to int, ok bool) {
	s := v.TextSel
	if !s.On || s.side != side || l == nil {
		return 0, 0, false
	}
	a, b := s.span()
	if i < a.row || i > b.row {
		return 0, 0, false
	}
	from, to = 0, len([]rune(l.Text))
	if i == a.row {
		from = a.col
	}
	if i == b.row {
		to = b.col
	}
	if a.row != b.row && i < b.row {
		to++
	}
	return from, to, from < to
}

func (v *DiffPane) drawTextSelection(gtx layout.Context, i int, side core.ThreadSide, l *gitdiff.Line, height int) {
	from, to, ok := v.selectedCols(i, side, l)
	if !ok {
		return
	}
	x0 := v.ColX(cellsOfRunes(l.Text, from))
	x1 := v.ColX(cellsOfRunes(l.Text, to))
	if to > len([]rune(l.Text)) {
		x1 = v.ColX(uiview.Cells(l.Text) + 1)
	}
	kit.FillRectAt(gtx, image.Rect(x0, 0, x1, height), theme.TextSelection)
}

func (v *DiffPane) SelectedText() string {
	if v.Md.On {
		return v.MdSelectedText()
	}
	s := v.TextSel
	if !s.On {
		return ""
	}
	a, b := s.span()
	var lines []string
	for i := a.row; i <= b.row && i < len(v.Rows); i++ {
		l, _ := v.Rows[i].LineOn(s.side, v.Unified)
		if l == nil {
			continue
		}
		r := []rune(l.Text)
		from, to := 0, len(r)
		if i == a.row {
			from = min(a.col, len(r))
		}
		if i == b.row {
			to = min(b.col, len(r))
		}
		if from > to {
			from = to
		}
		lines = append(lines, string(r[from:to]))
	}
	return strings.Join(lines, "\n")
}

func (v *DiffPane) SelectAll() {
	if v.Md.On {
		v.mdSelectAll()
		return
	}
	side := v.hoverSide
	if side == "" {
		side = core.SideNew
	}
	first, last := -1, -1
	for i := range v.Rows {
		if l, _ := v.Rows[i].LineOn(side, v.Unified); l != nil {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if first < 0 {
		return
	}
	l, _ := v.Rows[last].LineOn(side, v.Unified)
	v.TextSel = textSelection{On: true, side: side, a: textPos{first, 0}, b: textPos{last, len([]rune(l.Text))}}
}

func (v *DiffPane) selectionLines() (lineSelection, bool) {
	s := v.TextSel
	if !s.On {
		return lineSelection{}, false
	}
	a, b := s.span()
	return lineSelection{side: s.side, from: a.row, to: b.row}, true
}

func (v *DiffPane) copySelection(u *CodeView) bool {
	t := v.SelectedText()
	if t == "" {
		return false
	}
	u.SetPendingCopy(t)
	return true
}

func (u *CodeView) CopyDiffSelection() bool { return u.DiffPaneHere().copySelection(u) }

func (u *CodeView) ClearDiffSelection() bool {
	v := u.DiffPaneHere()
	if v.Md.TextSel.On {
		v.Md.TextSel = mdTextSel{}
		return true
	}
	if !v.TextSel.On {
		return false
	}
	v.TextSel = textSelection{}
	return true
}
