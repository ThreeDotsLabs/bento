package codeview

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
	On        bool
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

func MdRowTexts(r MdRow) []string {
	switch r.Kind {
	case MdRowTable:
		row := r.Block.Rows[r.index]
		out := make([]string, len(row))
		for i, c := range row {
			out[i] = plainOf(c)
		}
		return out
	case MdRowItem:
		var out []string
		for _, b := range r.own {
			out = append(out, blockTexts(b)...)
		}
		return out
	case MdRowBlock:
		return blockTexts(r.Block)
	case MdRowCode:
		return []string{mdExpandTabs(MdCodeLine(r))}
	}
	return nil
}

func blockTexts(b markdown.Block) []string {
	switch b.Kind {
	case markdown.Heading, markdown.Paragraph:
		return []string{plainOf(b.Inlines)}
	case markdown.Code:
		if isDiagram(b.Lang) {
			return nil
		}
		lines := strings.Split(b.Text, "\n")
		for i, l := range lines {
			lines[i] = mdExpandTabs(l)
		}
		return lines
	case markdown.Quote:
		var out []string
		for _, c := range b.Children {
			out = append(out, blockTexts(c)...)
		}
		return out
	case markdown.List:
		var out []string
		for _, it := range b.Items {
			for _, c := range it.Blocks {
				out = append(out, blockTexts(c)...)
			}
		}
		return out
	}
	return nil
}

func mdTextBlock(b markdown.Block) bool {
	switch b.Kind {
	case markdown.Heading, markdown.Paragraph, markdown.Quote, markdown.List:
		return true
	case markdown.Code:
		return !isDiagram(b.Lang)
	}
	return false
}

func (v *DiffPane) mdCellAt(i int, p f32.Point) (mdCell, image.Point, bool) {
	l := v.Md.lines[i]
	if l.Fold > 0 {
		return mdCell{}, image.Point{}, false
	}
	cells := v.mdLineCells(l)
	at := pt(p)
	if !v.Unified {
		half := (v.Md.width - 1) / 2
		if at.X < half {
			return cells[0], at, cells[0].row >= 0
		}
		return cells[1], at.Sub(image.Pt(half+1, 0)), cells[1].row >= 0
	}
	if len(cells) == 2 && i < len(v.Md.splits) && at.Y >= v.Md.splits[i] {
		return cells[1], at.Sub(image.Pt(0, v.Md.splits[i])), cells[1].row >= 0
	}
	return cells[0], at, cells[0].row >= 0
}

func (v *DiffPane) mdLineAt(i int, p f32.Point) (int, f32.Point) {
	y := int(p.Y)
	j, top := i, 0
	for y >= top+v.Md.heights[j] && j < len(v.Md.lines)-1 {
		top += v.Md.heights[j]
		j++
	}
	for y < top && j > 0 {
		j--
		top -= v.Md.heights[j]
	}
	x := p.X
	if v.doc != nil {
		x += float32(v.Md.lefts[i] - v.Md.lefts[j])
	}
	return j, f32.Pt(x, p.Y-float32(top))
}

func (v *DiffPane) mdPosAt(c mdCell, p image.Point) (mdTextPos, bool) {
	var parts []mdPartGeom
	for k := 0; ; k++ {
		g, ok := v.Md.geoms[mdPartKey{c.side, c.row, k}]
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
		if p.Y < g.origin.Y || p.Y >= g.origin.Y+g.layout.Size.Y {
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
	return mdTextPos{c.row, best, parts[best].layout.PosAt(p.Sub(parts[best].origin))}, true
}

func (v *DiffPane) mdPartText(side core.ThreadSide, row, part int) string {
	rows := v.Md.sideRows(side)
	if row < 0 || row >= len(rows) {
		return ""
	}
	texts := MdRowTexts(rows[row])
	if part < 0 || part >= len(texts) {
		return ""
	}
	return texts[part]
}

func (v *DiffPane) mdPressText(line int, side core.ThreadSide, pos mdTextPos, shift bool, now time.Time) {
	s := &v.Md.TextSel
	if shift && s.On && s.side == side {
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
		s.On, s.dragging, s.a, s.b = false, true, pos, pos
	case 2:
		from, to := WordAround(v.mdPartText(side, pos.row, pos.part), pos.off)
		s.On, s.dragging = from < to, false
		s.a, s.b = mdTextPos{pos.row, pos.part, from}, mdTextPos{pos.row, pos.part, to}
	default:
		n := utf8.RuneCountInString(v.mdPartText(side, pos.row, pos.part))
		s.On, s.dragging = n > 0, false
		s.a, s.b = mdTextPos{pos.row, pos.part, 0}, mdTextPos{pos.row, pos.part, n}
	}
}

func (v *DiffPane) mdDragText(line int, p f32.Point) {
	s := &v.Md.TextSel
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
		s.On = s.a != s.b
	}
}

func (v *DiffPane) mdSideCellAt(i int, side core.ThreadSide, p f32.Point) (mdCell, image.Point, bool) {
	l := v.Md.lines[i]
	if l.Fold > 0 {
		return mdCell{}, image.Point{}, false
	}
	cells := v.mdLineCells(l)
	for k, c := range cells {
		if c.side != side || c.row < 0 {
			continue
		}
		at := pt(p)
		switch {
		case !v.Unified && k == 1:
			at.X -= (v.Md.width-1)/2 + 1
		case v.Unified && k == 1 && i < len(v.Md.splits):
			at.Y -= v.Md.splits[i]
		}
		return c, at, true
	}
	return mdCell{}, image.Point{}, false
}

func (v *DiffPane) mdSelectedRange(key mdPartKey) (from, to int, ok bool) {
	s := v.Md.TextSel
	if !s.On || s.side != key.side {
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

func (v *DiffPane) mdSelectAll() {
	side := v.Md.hover.side
	if side == "" {
		side = core.SideNew
	}
	rows := v.Md.sideRows(side)
	first, last := -1, -1
	for i, r := range rows {
		if len(MdRowTexts(r)) == 0 {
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
	texts := MdRowTexts(rows[last])
	v.Md.TextSel = mdTextSel{On: true, side: side, a: mdTextPos{first, 0, 0}, b: mdTextPos{last, len(texts) - 1, utf8.RuneCountInString(texts[len(texts)-1])}}
}

func (v *DiffPane) MdSelectedText() string {
	s := v.Md.TextSel
	if !s.On {
		return ""
	}
	a, b := s.span()
	return mdTextBetween(v.Md.sideRows(s.side), a, b)
}

func mdTextBetween(rows []MdRow, a, b mdTextPos) string {
	var out strings.Builder
	prev := mdRowKind(-1)
	for i := a.row; i <= b.row && i < len(rows); i++ {
		r := rows[i]
		texts := MdRowTexts(r)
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
			if prev != r.Kind || r.Kind == MdRowBlock {
				out.WriteString("\n")
			}
		}
		sep := "\n"
		if r.Kind == MdRowTable {
			sep = "\t"
		}
		out.WriteString(strings.Join(parts, sep))
		prev = r.Kind
	}
	return out.String()
}
