package ui

import (
	"image"
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/term"
)

type termMark struct {
	c0, c1  int
	current bool
}

type termMarks struct {
	finder *finder
	gen    uint64
	rows   map[uint64][]termMark
}

func (m *termMarks) of(f *finder, hash uint64, cells []term.Cell) []termMark {
	if f != m.finder {
		m.finder = f
		m.gen++
		m.rows = nil
	}
	if marks, ok := m.rows[hash]; ok {
		return marks
	}
	if m.rows == nil || len(m.rows) > 1024 {
		m.rows = map[uint64][]termMark{}
	}
	text, cellOf := rowText(cells)
	var marks []termMark
	for _, sp := range f.line(text) {
		mk := termMark{c0: cellOf[sp.start], c1: cellOf[sp.end]}
		mk.current = selectedExactly(cells, mk.c0, mk.c1)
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

func markAt(marks []termMark, col int) int {
	for _, m := range marks {
		if col >= m.c0 && col < m.c1 {
			if m.current {
				return 2
			}
			return 1
		}
	}
	return 0
}

func selectMatch(t Terminal, m findMatch) {
	c0, c1 := m.col, m.col+m.length
	snap := t.Snapshot()
	if row := m.row - (snap.ScrollbackLines - snap.ScrollOffset); row >= 0 && row < snap.Rows {
		_, cellOf := rowText(snap.Cells[row*snap.Cols : (row+1)*snap.Cols])
		if c1 < len(cellOf) {
			c0, c1 = cellOf[c0], cellOf[c1]
		}
	}
	t.SelectRange(m.row, c0, m.row, c1-1)
}

func (v *termPane) findTicks(gtx layout.Context, st *termTag, size image.Point) {
	f := &st.find
	findTicks(gtx, size, len(f.matches), f.cur, max(st.findLines, st.rows), func(i int) int { return f.matches[i].row })
}
