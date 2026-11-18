package windowview

import (
	"image"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/term"
	"github.com/ThreeDotsLabs/bento/internal/ui/findview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type TermMark struct {
	C0, C1  int
	Current bool
}

type TermMarks struct {
	finder *findview.Finder
	gen    uint64
	rows   map[uint64][]TermMark
}

func (m *TermMarks) Of(f *findview.Finder, hash uint64, cells []term.Cell) []TermMark {
	if f != m.finder {
		m.finder = f
		m.gen++
		m.rows = nil
	}
	if marks, ok := m.rows[hash]; ok {
		return marks
	}
	if m.rows == nil || len(m.rows) > 1024 {
		m.rows = map[uint64][]TermMark{}
	}
	text, cellOf := rowText(cells)
	var marks []TermMark
	for _, sp := range f.Line(text) {
		mk := TermMark{C0: cellOf[sp.Start], C1: cellOf[sp.End]}
		mk.Current = selectedExactly(cells, mk.C0, mk.C1)
		marks = append(marks, mk)
	}
	m.rows[hash] = marks
	return marks
}

func rowText(cells []term.Cell) (string, []int) {
	end := len(cells)
	for end > 0 && (cells[end-1].Text == "" || cells[end-1].Text == " ") {
		end--
	}
	var b strings.Builder
	cellOf := make([]int, 0, end+1)
	for col := 0; col < end; col++ {
		c := cells[col]
		if c.Continuation {
			continue
		}
		if c.Text == "" {
			b.WriteByte(' ')
			cellOf = append(cellOf, col)
			continue
		}
		b.WriteString(c.Text)
		for range c.Text {
			cellOf = append(cellOf, col)
		}
	}
	return b.String(), append(cellOf, end)
}

func selectedExactly(cells []term.Cell, c0, c1 int) bool {
	if c0 >= c1 || (c0 > 0 && cells[c0-1].Selected) || (c1 < len(cells) && cells[c1].Selected) {
		return false
	}
	for _, c := range cells[c0:c1] {
		if !c.Selected {
			return false
		}
	}
	return true
}

func markAt(marks []TermMark, col int) int {
	for _, m := range marks {
		if col >= m.C0 && col < m.C1 {
			if m.Current {
				return 2
			}
			return 1
		}
	}
	return 0
}

func selectMatch(t uiview.Terminal, m findview.FindMatch) {
	c0, c1 := m.Col, m.Col+m.Length
	snap := t.Snapshot()
	if row := m.Row - (snap.ScrollbackLines - snap.ScrollOffset); row >= 0 && row < snap.Rows {
		_, cellOf := rowText(snap.Cells[row*snap.Cols : (row+1)*snap.Cols])
		if c1 < len(cellOf) {
			c0, c1 = cellOf[c0], cellOf[c1]
		}
	}
	t.SelectRange(m.Row, c0, m.Row, c1-1)
}

func (v *TermPane) findTicks(gtx layout.Context, st *TermTag, size image.Point) {
	f := &st.Find
	findview.FindTicks(gtx, size, len(f.Matches), f.Cur, max(st.findLines, st.rows), func(i int) int { return f.Matches[i].Row })
}

func (v *TermPane) openFind(gtx layout.Context, st *TermTag) { st.Find.OpenBar(gtx) }

func (v *TermPane) findInput(u *WindowView, gtx layout.Context, st *TermTag, t uiview.Terminal) {
	f := &st.Find
	step, changed, closed := u.FindBarInput(gtx, f)
	if closed {
		gtx.Execute(key.FocusCmd{Tag: &st.Tag})
		return
	}
	if !f.Open || (!changed && step == 0) {
		return
	}
	text := t.Text(false)
	f.Matches, st.findLines = f.Finder.Text(text), strings.Count(text, "\n")+1
	snap := t.Snapshot()
	top := snap.ScrollbackLines - snap.ScrollOffset
	if changed {
		f.Cur = findview.LastMatchUpTo(f.Matches, top+snap.Rows-1)
	}
	if f.Step(step) {
		m := f.Matches[f.Cur]
		if m.Row < top || m.Row >= top+snap.Rows {
			st.sub = 0
			t.ScrollToRow(max(m.Row-st.rows/2, 0))
		}
		selectMatch(t, m)
	}
}

func (v *TermPane) layoutFind(u *WindowView, gtx layout.Context, st *TermTag, pane core.Pane) layout.Dimensions {
	return layout.Inset{Top: theme.PadSmall, Right: theme.Pad + theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.LayoutFindBar(gtx, &st.Find, "find:"+string(pane.ID), "Find in terminal")
	})
}
