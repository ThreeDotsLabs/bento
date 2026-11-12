package ui

import (
	"image"
	"time"

	"gioui.org/font"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/term"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type termRows struct {
	look    termLook
	rows    map[uint64]*termRow
	spare   []*termRow
	frame   uint64
	drawnAt time.Time
}

const termRowsKeep = 10 * time.Second

type termLook struct {
	shaper        *text.Shaper
	cellW, cellH  int
	ascent        int
	size          unit.Sp
	metric        unit.Metric
	scheme        theme.TerminalScheme
	regular, bold font.Font
	locale        system.Locale
}

type termRow struct {
	ops  op.Ops
	call op.CallOp
	used uint64
}

func (r *termRows) begin(look termLook, now time.Time) {
	if look != r.look {
		r.look = look
		r.rows, r.spare = nil, nil
	}
	if r.rows == nil {
		r.rows = make(map[uint64]*termRow)
	}
	if !now.Equal(r.drawnAt) || r.frame == 0 {
		r.frame++
	}
	r.drawnAt = now
}

func (r *termRows) row(hash uint64) (row *termRow, fresh bool) {
	row, ok := r.rows[hash]
	if !ok {
		if n := len(r.spare); n > 0 {
			row, r.spare = r.spare[n-1], r.spare[:n-1]
		} else {
			row = &termRow{}
		}
		r.rows[hash] = row
	}
	row.used = r.frame
	return row, !ok
}

func (r *termRows) end(onScreen int) {
	if len(r.rows) <= 2*onScreen+32 {
		return
	}
	for hash, row := range r.rows {
		if row.used != r.frame {
			delete(r.rows, hash)
			row.ops.Reset()
			row.call = op.CallOp{}
			r.spare = append(r.spare, row)
		}
	}
}

func (r *termRows) forgetHidden(now time.Time) {
	if r.rows != nil && now.Sub(r.drawnAt) > termRowsKeep {
		r.rows, r.spare = nil, nil
	}
}

func (v *termPane) drawRows(u *UI, gtx layout.Context, snap term.Snapshot, rows *termRows, find *finder, found *termMarks, below bool) {
	rows.begin(termLook{
		shaper: u.th.Shaper, cellW: v.cellW, cellH: v.cellH, ascent: v.ascent,
		size: v.size, metric: gtx.Metric, scheme: v.sc,
		regular: u.terminalFont(gtx, false), bold: u.terminalFont(gtx, true), locale: gtx.Locale,
	}, gtx.Now)
	n := snap.Rows
	if below && len(snap.Below) == snap.Cols {
		n++
	}
	for row := range n {
		var cells []term.Cell
		var hash uint64
		switch {
		case row == snap.Rows:
			cells, hash = snap.Below, snap.BelowHash
		case row < len(snap.RowHash):
			cells, hash = snap.Cells[row*snap.Cols:(row+1)*snap.Cols], snap.RowHash[row]
		default:
			cells = snap.Cells[row*snap.Cols : (row+1)*snap.Cols]
			hash = term.HashRow(cells)
		}
		var marks []termMark
		if find != nil {
			if marks = found.of(find, hash, cells); len(marks) > 0 {
				hash ^= found.gen * 0x9E3779B97F4A7C15
			}
			for _, m := range marks {
				if m.current {
					u.findShown.current++
				} else {
					u.findShown.matches++
				}
			}
		}
		rec, fresh := rows.row(hash)
		if fresh {
			rgtx := gtx
			rgtx.Ops = &rec.ops
			macro := op.Record(rgtx.Ops)
			v.drawRow(u, rgtx, cells, 0, marks)
			rec.call = macro.Stop()
		}
		at := op.Offset(image.Pt(0, row*v.cellH)).Push(gtx.Ops)
		rec.call.Add(gtx.Ops)
		at.Pop()
	}
	rows.end(n)
}
