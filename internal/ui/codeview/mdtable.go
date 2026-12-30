package codeview

import (
	"fmt"
	"image"
	"math"
	"slices"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/markdown"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const mdGridLine = 1

const mdTableBar unit.Dp = 12

type MdTableColumn struct {
	Min, Max, Pad int
}

func MdColumnWidths(cols []MdTableColumn, limit, col, room int) []int {
	out := make([]int, len(cols))
	widest := 0
	for i, c := range cols {
		out[i] = c.Max + c.Pad
		widest += out[i]
	}
	if widest <= col {
		return out
	}
	pref := make([]float64, len(cols))
	sum, narrowest := 0.0, 0.0
	for i, c := range cols {
		pref[i] = float64(max(c.Min, min(c.Max, limit)) + c.Pad)
		sum += pref[i]
		narrowest += float64(c.Min + c.Pad)
	}
	target := math.Max(narrowest, math.Min(float64(room), math.Max(float64(col), sum)))
	extra := target - sum
	all := 0.0
	for i, c := range cols {
		if extra > 0 {
			all += float64(c.Max+c.Pad) - pref[i]
		} else {
			all += pref[i] - float64(c.Min+c.Pad)
		}
	}
	at := 0.0
	for i, c := range cols {
		w := pref[i]
		switch {
		case all <= 0:
		case extra > 0:
			want := float64(c.Max+c.Pad) - pref[i]
			w += math.Min(want, extra*want/all)
		case extra < 0:
			w += extra * (pref[i] - float64(c.Min+c.Pad)) / all
		}
		out[i] = int(math.Round(at+w)) - int(math.Round(at))
		at += w
	}
	return out
}

type mdTableStamp struct {
	st     *MdStyle
	shaper *text.Shaper
	perSp  float32
	locale system.Locale
	rows   *[]markdown.Cell
	n      int
}

type MdTableLaid struct {
	stamp     mdTableStamp
	Cols      []MdTableColumn
	col, room int
	fitted    bool
	Widths    []int
	Total     int
	heights   []int
	scrollX   int
	bar       widget.Scrollbar
}

func (t *MdTableLaid) shown() int { return min(t.Total, t.room) }

func (t *MdTableLaid) over() int { return max(t.Total-t.room, 0) }

func (u *CodeView) MdTableFit(gtx layout.Context, t *MdTableLaid, st *MdStyle, b markdown.Block, col, room int) {
	if len(b.Rows) == 0 {
		*t = MdTableLaid{}
		return
	}
	stamp := mdTableStamp{st: st, shaper: u.Th.Shaper, perSp: gtx.Metric.PxPerSp, locale: gtx.Locale, rows: &b.Rows[0], n: len(b.Rows)}
	size := st.TableSize()
	if t.stamp != stamp {
		t.stamp, t.fitted = stamp, false
		t.Cols = u.mdTableMeasure(gtx, st, b)
	}
	if t.fitted && t.col == col && t.room == room {
		return
	}
	t.col, t.room, t.fitted = col, room, true
	t.Total = 0
	if st.Table.Grid {
		t.Total = mdGridLine
	}
	t.Widths = MdColumnWidths(t.Cols, EmPx(gtx, size, st.Table.Cap), col-t.Total, room-t.Total)
	for _, w := range t.Widths {
		t.Total += w
	}
}

func (u *CodeView) mdTableMeasure(gtx layout.Context, st *MdStyle, b markdown.Block) []MdTableColumn {
	n := 0
	for _, row := range b.Rows {
		n = max(n, len(row))
	}
	cols := make([]MdTableColumn, n)
	pad := EmPx(gtx, st.TableSize(), st.Table.PadX)
	for ci := range cols {
		cols[ci].Pad = 2 * pad
		if st.Table.Grid {
			cols[ci].Pad += mdGridLine
			continue
		}
		if ci == 0 {
			cols[ci].Pad -= pad
		}
		if ci == n-1 {
			cols[ci].Pad -= pad
		}
	}
	var spans []ProseSpan
	for ri, row := range b.Rows {
		run := u.TableRun(gtx, st, ri == 0, ProseLeft)
		for ci, cell := range row {
			pictures := u.cellPictures(cell)
			if pictures {
				cell = cellWords(cell)
			}
			spans = spans[:0]
			for _, x := range cell {
				spans = append(spans, st.Span(x, run))
			}
			lo, hi := MeasureProse(gtx, u.Th.Shaper, spans, run.Lead.Browser)
			if pictures {
				lo, hi = max(lo, gtx.Dp(mdCellPictureLeast)), max(hi, gtx.Dp(mdCellPictureWant))
			}
			cols[ci].Min, cols[ci].Max = max(cols[ci].Min, lo), max(cols[ci].Max, hi)
		}
	}
	return cols
}

func mdAlign(b markdown.Block, ci int) proseAlign {
	if ci >= len(b.Aligns) {
		return ProseLeft
	}
	switch b.Aligns[ci] {
	case markdown.AlignCenter:
		return ProseCentre
	case markdown.AlignRight:
		return ProseRight
	}
	return ProseLeft
}

func mdHeadAlign(b markdown.Block, ci int) proseAlign {
	if ci >= len(b.Aligns) || b.Aligns[ci] == markdown.AlignNone {
		return ProseCentre
	}
	return mdAlign(b, ci)
}

func (u *CodeView) mdTableCells(gtx layout.Context, id string, st *MdStyle, t *MdTableLaid, b markdown.Block, ri int, marks [][]MarkedInline, open func(string)) layout.Dimensions {
	over := t.over()
	if over == 0 {
		t.scrollX = 0
		return u.mdTableLine(gtx, id, st, t, b, ri, marks, open)
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: t, Kinds: pointer.Scroll, ScrollX: pointer.ScrollRange{Min: -t.scrollX, Max: over - t.scrollX}})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Scroll {
			t.scrollX += int(e.Scroll.X)
		}
	}
	shown, last := t.shown(), ri == len(b.Rows)-1
	bar := gtx.Dp(mdTableBar)
	thumb := func() (float32, float32) {
		return float32(t.scrollX) / float32(t.Total), float32(t.scrollX+shown) / float32(t.Total)
	}
	if last {
		from, to := thumb()
		t.scrollX += int(uiview.ScrollbarDelta(gtx, &t.bar, layout.Horizontal, image.Rect(0, 0, shown, bar), from, to) * float32(t.Total))
	}
	t.scrollX = min(max(t.scrollX, 0), over)

	base := u.proseOrigin()
	u.setProseOrigin(base.Sub(image.Pt(t.scrollX, 0)))
	m := op.Record(gtx.Ops)
	off := op.Offset(image.Pt(-t.scrollX, 0)).Push(gtx.Ops)
	d := u.mdTableLine(gtx, id, st, t, b, ri, marks, open)
	off.Pop()
	cells := m.Stop()
	u.setProseOrigin(base)

	size := image.Pt(shown, d.Size.Y)
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, t)
	cells.Add(gtx.Ops)
	area.Pop()
	if last {
		track := image.Rect(0, size.Y, shown, size.Y+bar)
		a := clip.Rect(track).Push(gtx.Ops)
		kit.SemanticArea(gtx, "md-table-scroll")
		a.Pop()
		u.liveControl(track)
		from, to := thumb()
		uiview.LayoutScrollbar(gtx, &t.bar, layout.Horizontal, track, from, to)
		size.Y += bar
	}
	return layout.Dimensions{Size: size}
}

func (u *CodeView) mdTableLine(gtx layout.Context, id string, st *MdStyle, t *MdTableLaid, b markdown.Block, ri int, marks [][]MarkedInline, open func(string)) layout.Dimensions {
	if st.Table.Grid {
		return u.mdGridCells(gtx, id, st, t, b, ri, open)
	}
	size := st.TableSize()
	padY := EmPx(gtx, size, st.Table.PadY)
	var height int
	if ri == 0 && len(t.Widths) > 0 {
		if len(t.heights) != len(t.Widths) {
			t.heights = make([]int, len(t.Widths))
		}
		m := op.Record(gtx.Ops)
		height = u.mdTableRow(gtx, id, st, t, b, ri, marks, open, 0)
		m.Stop()
		u.mdTableRow(gtx, id, st, t, b, ri, marks, open, slices.Max(t.heights))
	} else {
		height = u.mdTableRow(gtx, id, st, t, b, ri, marks, open, 0)
	}
	h := 2*padY + height
	rule := theme.Border
	if ri == 0 {
		rule = theme.BorderLight
	}
	kit.FillRectAt(gtx, image.Rect(0, h, t.Total, h+1), rule)
	return layout.Dimensions{Size: image.Pt(t.Total, h+1)}
}

func (u *CodeView) mdTableRow(gtx layout.Context, id string, st *MdStyle, t *MdTableLaid, b markdown.Block, ri int, marks [][]MarkedInline, open func(string), stand int) int {
	size := st.TableSize()
	padX, padY := EmPx(gtx, size, st.Table.PadX), EmPx(gtx, size, st.Table.PadY)
	line := EmPx(gtx, size, st.Table.Line)
	base := u.proseOrigin()
	row := b.Rows[ri]
	grid := st.Table.Grid
	x, height := 0, line
	if grid {
		x = mdGridLine
		if ri == 0 {
			padY += mdGridLine
		}
	}
	for ci, cw := range t.Widths {
		left, right := padX, padX
		align := mdAlign(b, ci)
		if grid {
			right += mdGridLine
			if ri == 0 {
				align = mdHeadAlign(b, ci)
			}
		} else {
			if ci == 0 {
				left = 0
			}
			if ci == len(t.Widths)-1 {
				right = 0
			}
		}
		run := u.TableRun(gtx, st, ri == 0, align)
		cgtx := gtx
		cgtx.Constraints = layout.Constraints{Max: image.Pt(max(cw-left-right, 0), gtx.Constraints.Max.Y)}
		at := image.Pt(x+left, padY)
		switch {
		case stand > 0 && grid:
			at.Y += (stand - t.heights[ci]) / 2
		case stand > 0:
			at.Y += stand - t.heights[ci]
		}
		off := op.Offset(at).Push(gtx.Ops)
		u.setProseOrigin(base.Add(at))
		cid := fmt.Sprintf("%s/%d", id, ci)
		var d layout.Dimensions
		if ci < len(marks) && marks[ci] != nil {
			d = u.mdMarkedText(cgtx, cid, marks[ci], run, open)
		} else {
			var in []markdown.Inline
			if ci < len(row) {
				in = row[ci]
			}
			if w := u.mdCellMedia(cid, in, run, open); w != nil {
				d = w(cgtx)
			} else {
				d = u.mdText(cgtx, cid, in, run, open)
			}
		}
		off.Pop()
		x += cw
		height = max(height, d.Size.Y)
		if ci < len(t.heights) {
			t.heights[ci] = d.Size.Y
		}
	}
	return height
}

func (u *CodeView) mdGridCells(gtx layout.Context, id string, st *MdStyle, t *MdTableLaid, b markdown.Block, ri int, open func(string)) layout.Dimensions {
	if len(t.Widths) == 0 {
		return layout.Dimensions{}
	}
	if len(t.heights) != len(t.Widths) {
		t.heights = make([]int, len(t.Widths))
	}
	m := op.Record(gtx.Ops)
	height := u.mdTableRow(gtx, id, st, t, b, ri, nil, open, 0)
	cells := m.Stop()
	if slices.Min(t.heights) != slices.Max(t.heights) {
		m = op.Record(gtx.Ops)
		u.mdTableRow(gtx, id, st, t, b, ri, nil, open, slices.Max(t.heights))
		cells = m.Stop()
	}
	top := 0
	if ri == 0 {
		top = mdGridLine
		kit.FillRectAt(gtx, image.Rect(0, 0, t.Total, top), theme.BorderLight)
	}
	bottom := top + 2*EmPx(gtx, st.TableSize(), st.Table.PadY) + height
	if ri > 0 && ri%2 == 0 {
		kit.FillRectAt(gtx, image.Rect(0, top, t.Total, bottom), theme.SurfaceRaised)
	}
	cells.Add(gtx.Ops)
	kit.FillRectAt(gtx, image.Rect(0, bottom, t.Total, bottom+mdGridLine), theme.BorderLight)
	x := 0
	kit.FillRectAt(gtx, image.Rect(x, top, x+mdGridLine, bottom), theme.BorderLight)
	for _, w := range t.Widths {
		x += w
		kit.FillRectAt(gtx, image.Rect(x, top, x+mdGridLine, bottom), theme.BorderLight)
	}
	return layout.Dimensions{Size: image.Pt(t.Total, bottom+mdGridLine)}
}

func (u *CodeView) mdTableBlock(gtx layout.Context, id string, st *MdStyle, b markdown.Block, open func(string)) layout.Dimensions {
	state := u.MdRef().text(id)
	if state.table == nil {
		state.table = &MdTableLaid{}
	}
	room := gtx.Constraints.Max.X
	u.MdTableFit(gtx, state.table, st, b, room, room)
	base, y := u.proseOrigin(), 0
	for ri := range b.Rows {
		off := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		u.setProseOrigin(base.Add(image.Pt(0, y)))
		d := u.mdTableCells(gtx, fmt.Sprintf("%s/%d", id, ri), st, state.table, b, ri, nil, open)
		off.Pop()
		y += d.Size.Y
	}
	return layout.Dimensions{Size: image.Pt(state.table.shown(), y)}
}
