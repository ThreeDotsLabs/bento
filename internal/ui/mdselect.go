package ui

import (
	"image"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"gioui.org/f32"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/markdown"
)

type mdTextPos struct{ row, part, off int }

func (p mdTextPos) before(q mdTextPos) bool {
	if p.row != q.row {
		return p.row < q.row
	}
	if p.part != q.part {
		return p.part < q.part
	}
	return p.off < q.off
}

type mdTextSel struct {
	on        bool
	dragging  bool
	side      core.ThreadSide
	a, b      mdTextPos
	clicks    int
	lastPress time.Time
	lastLine  int
}

func (s mdTextSel) span() (from, to mdTextPos) {
	if s.b.before(s.a) {
		return s.b, s.a
	}
	return s.a, s.b
}

func mdRowTexts(r mdRow) []string {
	switch r.kind {
	case mdRowTable:
		row := r.block.Rows[r.index]
		out := make([]string, len(row))
		for i, c := range row {
			out[i] = plainOf(c)
		}
		return out
	case mdRowItem:
		if len(r.own) == 1 {
			return blockTexts(r.own[0])
		}
		return nil
	case mdRowBlock:
		return blockTexts(r.block)
	case mdRowCode:
		return []string{mdExpandTabs(mdCodeLine(r))}
	}
	return nil
}

func blockTexts(b markdown.Block) []string {
	switch b.Kind {
	case markdown.Heading, markdown.Paragraph:
		return []string{plainOf(b.Inlines)}
	case markdown.Quote:
		var out []string
		for _, c := range b.Children {
			out = append(out, blockTexts(c)...)
		}
		return out
	}
	return nil
}

func (v *diffPane) mdCellAt(i int, p f32.Point) (mdCell, image.Point, bool) {
	l := v.md.lines[i]
	if l.fold > 0 {
		return mdCell{}, image.Point{}, false
	}
	cells := v.mdLineCells(l)
	at := pt(p)
	if !v.unified {
		half := (v.md.width - 1) / 2
		if at.X < half {
			return cells[0], at, cells[0].row >= 0
		}
		return cells[1], at.Sub(image.Pt(half+1, 0)), cells[1].row >= 0
	}
	if len(cells) == 2 && i < len(v.md.splits) && at.Y >= v.md.splits[i] {
		return cells[1], at.Sub(image.Pt(0, v.md.splits[i])), cells[1].row >= 0
	}
	return cells[0], at, cells[0].row >= 0
}

func (v *diffPane) mdLineAt(i int, p f32.Point) (int, f32.Point) {
	y := int(p.Y)
	j, top := i, 0
	for y >= top+v.md.heights[j] && j < len(v.md.lines)-1 {
		top += v.md.heights[j]
		j++
	}
	for y < top && j > 0 {
		j--
		top -= v.md.heights[j]
	}
	x := p.X
	if v.doc != nil {
		x += float32(v.md.lefts[i] - v.md.lefts[j])
	}
	return j, f32.Pt(x, p.Y-float32(top))
}

func (v *diffPane) mdPosAt(c mdCell, p image.Point) (mdTextPos, bool) {
	var parts []mdPartGeom
	for k := 0; ; k++ {
		g, ok := v.md.geoms[mdPartKey{c.side, c.row, k}]
		if !ok {
			break
		}
		parts = append(parts, g)
	}
	if len(parts) == 0 {
		return mdTextPos{}, false
	}
	best := -1
	for k, g := range parts {
		if p.Y < g.origin.Y || p.Y >= g.origin.Y+g.layout.size.Y {
			continue
		}
		if best < 0 || g.origin.X <= p.X {
			best = k
		}
	}
	if best < 0 {
		best = 0
		for k, g := range parts {
			if p.Y >= g.origin.Y && (k == 0 || g.origin.X <= p.X) {
				best = k
			}
		}
	}
	return mdTextPos{c.row, best, parts[best].layout.posAt(p.Sub(parts[best].origin))}, true
}

func (v *diffPane) mdPartText(side core.ThreadSide, row, part int) string {
	rows := v.md.sideRows(side)
	if row < 0 || row >= len(rows) {
		return ""
	}
	texts := mdRowTexts(rows[row])
	if part < 0 || part >= len(texts) {
		return ""
	}
	return texts[part]
}

func (v *diffPane) mdPressText(line int, side core.ThreadSide, pos mdTextPos, shift bool, now time.Time) {
	s := &v.md.textSel
	if shift && s.on && s.side == side {
		s.b = pos
		return
	}
	if now.Sub(s.lastPress) < 400*time.Millisecond && s.lastLine == line && s.side == side {
		s.clicks++
	} else {
		s.clicks = 1
	}
	s.lastPress, s.lastLine, s.side = now, line, side
	switch s.clicks {
	case 1:
		s.on, s.dragging, s.a, s.b = false, true, pos, pos
	case 2:
		from, to := wordAround(v.mdPartText(side, pos.row, pos.part), pos.off)
		s.on, s.dragging = from < to, false
		s.a, s.b = mdTextPos{pos.row, pos.part, from}, mdTextPos{pos.row, pos.part, to}
	default:
		n := utf8.RuneCountInString(v.mdPartText(side, pos.row, pos.part))
		s.on, s.dragging = n > 0, false
		s.a, s.b = mdTextPos{pos.row, pos.part, 0}, mdTextPos{pos.row, pos.part, n}
	}
}

func (v *diffPane) mdDragText(line int, p f32.Point) {
	s := &v.md.textSel
	if !s.dragging {
		return
	}
	c, local, ok := v.mdCellAt(line, p)
	if !ok || c.side != s.side {
		c, local, ok = v.mdSideCellAt(line, s.side, p)
		if !ok {
			return
		}
	}
	if pos, ok := v.mdPosAt(c, local); ok {
		s.b = pos
		s.on = s.a != s.b
	}
}

func (v *diffPane) mdSideCellAt(i int, side core.ThreadSide, p f32.Point) (mdCell, image.Point, bool) {
	l := v.md.lines[i]
	if l.fold > 0 {
		return mdCell{}, image.Point{}, false
	}
	cells := v.mdLineCells(l)
	for k, c := range cells {
		if c.side != side || c.row < 0 {
			continue
		}
		at := pt(p)
		switch {
		case !v.unified && k == 1:
			at.X -= (v.md.width-1)/2 + 1
		case v.unified && k == 1 && i < len(v.md.splits):
			at.Y -= v.md.splits[i]
		}
		return c, at, true
	}
	return mdCell{}, image.Point{}, false
}

func (v *diffPane) mdSelectedRange(key mdPartKey) (from, to int, ok bool) {
	s := v.md.textSel
	if !s.on || s.side != key.side {
		return 0, 0, false
	}
	a, b := s.span()
	at := mdTextPos{key.row, key.part, 0}
	end := mdTextPos{key.row, key.part, math.MaxInt}
	if end.before(a) || b.before(at) {
		return 0, 0, false
	}
	from, to = 0, math.MaxInt
	if a.row == key.row && a.part == key.part {
		from = a.off
	}
	if b.row == key.row && b.part == key.part {
		to = b.off
	}
	return from, to, from < to
}

func (v *diffPane) mdSelectAll() {
	side := v.md.hover.side
	if side == "" {
		side = core.SideNew
	}
	rows := v.md.sideRows(side)
	first, last := -1, -1
	for i, r := range rows {
		if len(mdRowTexts(r)) == 0 {
			continue
		}
		if first < 0 {
			first = i
		}
		last = i
	}
	if first < 0 {
		return
	}
	texts := mdRowTexts(rows[last])
	v.md.textSel = mdTextSel{on: true, side: side, a: mdTextPos{first, 0, 0}, b: mdTextPos{last, len(texts) - 1, utf8.RuneCountInString(texts[len(texts)-1])}}
}

func (v *diffPane) mdSelectedText() string {
	s := v.md.textSel
	if !s.on {
		return ""
	}
	a, b := s.span()
	rows := v.md.sideRows(s.side)
	var out strings.Builder
	prev := mdRowKind(-1)
	for i := a.row; i <= b.row && i < len(rows); i++ {
		r := rows[i]
		texts := mdRowTexts(r)
		var parts []string
		for k, t := range texts {
			from, to := 0, utf8.RuneCountInString(t)
			if i == a.row && k < a.part || i == b.row && k > b.part {
				continue
			}
			if i == a.row && k == a.part {
				from = min(a.off, to)
			}
			if i == b.row && k == b.part {
				to = min(b.off, to)
			}
			parts = append(parts, string([]rune(t)[from:max(from, to)]))
		}
		if len(parts) == 0 {
			continue
		}
		if out.Len() > 0 {
			out.WriteString("\n")
			if prev != r.kind || r.kind == mdRowBlock {
				out.WriteString("\n")
			}
		}
		sep := "\n"
		if r.kind == mdRowTable {
			sep = "\t"
		}
		out.WriteString(strings.Join(parts, sep))
		prev = r.kind
	}
	return out.String()
}
