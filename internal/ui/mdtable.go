package ui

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
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const mdGridLine = 1

const mdTableBar unit.Dp = 12

type mdTableColumn struct {
	Min, Max, Pad int
}

func mdColumnWidths(cols []mdTableColumn, limit, col, room int) []int {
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
	st     *mdStyle
	shaper *text.Shaper
	perSp  float32
	locale system.Locale
	rows   *[]markdown.Cell
	n      int
}

type mdTableLaid struct {
	stamp     mdTableStamp
	cols      []mdTableColumn
	col, room int
	fitted    bool
	widths    []int
	total     int
	heights   []int
	scrollX   int
	bar       widget.Scrollbar
}

func (t *mdTableLaid) shown() int { return min(t.total, t.room) }

func (t *mdTableLaid) over() int { return max(t.total-t.room, 0) }

func (u *UI) mdTableFit(gtx layout.Context, t *mdTableLaid, st *mdStyle, b markdown.Block, col, room int) {
	if len(b.Rows) == 0 {
		*t = mdTableLaid{}
		return
	}
	stamp := mdTableStamp{st: st, shaper: u.th.Shaper, perSp: gtx.Metric.PxPerSp, locale: gtx.Locale, rows: &b.Rows[0], n: len(b.Rows)}
	size := st.tableSize()
	if t.stamp != stamp {
		t.stamp, t.fitted = stamp, false
		t.cols = u.mdTableMeasure(gtx, st, b)
	}
	if t.fitted && t.col == col && t.room == room {
		return
	}
	t.col, t.room, t.fitted = col, room, true
	t.total = 0
	if st.Table.Grid {
		t.total = mdGridLine
	}
	t.widths = mdColumnWidths(t.cols, emPx(gtx, size, st.Table.Cap), col-t.total, room-t.total)
	for _, w := range t.widths {
		t.total += w
	}
}

func (u *UI) mdTableMeasure(gtx layout.Context, st *mdStyle, b markdown.Block) []mdTableColumn {
	n := 0
	for _, row := range b.Rows {
		n = max(n, len(row))
	}
	cols := make([]mdTableColumn, n)
	pad := emPx(gtx, st.tableSize(), st.Table.PadX)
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
	var spans []proseSpan
	for ri, row := range b.Rows {
		run := u.tableRun(gtx, st, ri == 0, proseLeft)
		for ci, cell := range row {
			spans = spans[:0]
			for _, x := range cell {
				spans = append(spans, st.span(x, run))
			}
			lo, hi := measureProse(gtx, u.th.Shaper, spans, run.Lead.Browser)
			cols[ci].Min, cols[ci].Max = max(cols[ci].Min, lo), max(cols[ci].Max, hi)
		}
	}
	return cols
}

func mdAlign(b markdown.Block, ci int) proseAlign {
	if ci >= len(b.Aligns) {
		return proseLeft
	}
	switch b.Aligns[ci] {
	case markdown.AlignCenter:
		return proseCentre
	case markdown.AlignRight:
		return proseRight
	}
	return proseLeft
}

func mdHeadAlign(b markdown.Block, ci int) proseAlign {
	if ci >= len(b.Aligns) || b.Aligns[ci] == markdown.AlignNone {
		return proseCentre
	}
	return mdAlign(b, ci)
}

func (u *UI) mdTableCells(gtx layout.Context, id string, st *mdStyle, t *mdTableLaid, b markdown.Block, ri int, marks [][]markedInline, open func(string)) layout.Dimensions {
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
		return float32(t.scrollX) / float32(t.total), float32(t.scrollX+shown) / float32(t.total)
	}
	if last {
		from, to := thumb()
		t.scrollX += int(scrollbarDelta(gtx, &t.bar, layout.Horizontal, image.Rect(0, 0, shown, bar), from, to) * float32(t.total))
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
		semanticArea(gtx, "md-table-scroll")
		a.Pop()
		from, to := thumb()
		layoutScrollbar(gtx, &t.bar, layout.Horizontal, track, from, to)
		size.Y += bar
	}
	return layout.Dimensions{Size: size}
}

func (u *UI) mdTableLine(gtx layout.Context, id string, st *mdStyle, t *mdTableLaid, b markdown.Block, ri int, marks [][]markedInline, open func(string)) layout.Dimensions {
	if st.Table.Grid {
		return u.mdGridCells(gtx, id, st, t, b, ri, open)
	}
	size := st.tableSize()
	padY := emPx(gtx, size, st.Table.PadY)
	var height int
	if ri == 0 && len(t.widths) > 0 {
		if len(t.heights) != len(t.widths) {
			t.heights = make([]int, len(t.widths))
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
	fillRectAt(gtx, image.Rect(0, h, t.total, h+1), rule)
	return layout.Dimensions{Size: image.Pt(t.total, h+1)}
}

func (u *UI) mdTableRow(gtx layout.Context, id string, st *mdStyle, t *mdTableLaid, b markdown.Block, ri int, marks [][]markedInline, open func(string), stand int) int {
	size := st.tableSize()
	padX, padY := emPx(gtx, size, st.Table.PadX), emPx(gtx, size, st.Table.PadY)
	line := emPx(gtx, size, st.Table.Line)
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
	for ci, cw := range t.widths {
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
			if ci == len(t.widths)-1 {
				right = 0
			}
		}
		run := u.tableRun(gtx, st, ri == 0, align)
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
			d = u.mdText(cgtx, cid, in, run, open)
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

func (u *UI) mdGridCells(gtx layout.Context, id string, st *mdStyle, t *mdTableLaid, b markdown.Block, ri int, open func(string)) layout.Dimensions {
	if len(t.widths) == 0 {
		return layout.Dimensions{}
	}
	if len(t.heights) != len(t.widths) {
		t.heights = make([]int, len(t.widths))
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
		fillRectAt(gtx, image.Rect(0, 0, t.total, top), theme.BorderLight)
	}
	bottom := top + 2*emPx(gtx, st.tableSize(), st.Table.PadY) + height
	if ri > 0 && ri%2 == 0 {
		fillRectAt(gtx, image.Rect(0, top, t.total, bottom), theme.SurfaceRaised)
	}
	cells.Add(gtx.Ops)
	fillRectAt(gtx, image.Rect(0, bottom, t.total, bottom+mdGridLine), theme.BorderLight)
	x := 0
	fillRectAt(gtx, image.Rect(x, top, x+mdGridLine, bottom), theme.BorderLight)
	for _, w := range t.widths {
		x += w
		fillRectAt(gtx, image.Rect(x, top, x+mdGridLine, bottom), theme.BorderLight)
	}
	return layout.Dimensions{Size: image.Pt(t.total, bottom+mdGridLine)}
}

func (u *UI) mdTableBlock(gtx layout.Context, id string, st *mdStyle, b markdown.Block, open func(string)) layout.Dimensions {
	state := u.md.text(id)
	if state.table == nil {
		state.table = &mdTableLaid{}
	}
	room := gtx.Constraints.Max.X
	u.mdTableFit(gtx, state.table, st, b, room, room)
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
