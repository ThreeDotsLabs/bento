package windowview

import (
	"image"
	"image/color"
	"strings"
	"time"
	"unicode/utf8"

	"gioui.org/font"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/text"
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/term"
	"github.com/ThreeDotsLabs/bento/internal/ui/findview"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type TermRows struct {
	look    TermLook
	Rows    map[uint64]*termRow
	Spare   []*termRow
	frame   uint64
	DrawnAt time.Time
}

const TermRowsKeep = 10 * time.Second

type TermLook struct {
	shaper        *text.Shaper
	CellW, CellH  int
	ascent        int
	size          unit.Sp
	metric        unit.Metric
	scheme        theme.TerminalScheme
	regular, bold font.Font
	locale        system.Locale
}

type termRow struct {
	Ops  op.Ops
	Call op.CallOp
	used uint64
}

func (r *TermRows) Begin(look TermLook, now time.Time) {
	if look != r.look {
		r.look = look
		r.Rows, r.Spare = nil, nil
	}
	if r.Rows == nil {
		r.Rows = make(map[uint64]*termRow)
	}
	if !now.Equal(r.DrawnAt) || r.frame == 0 {
		r.frame++
	}
	r.DrawnAt = now
}

func (r *TermRows) Row(hash uint64) (row *termRow, fresh bool) {
	row, ok := r.Rows[hash]
	if !ok {
		if n := len(r.Spare); n > 0 {
			row, r.Spare = r.Spare[n-1], r.Spare[:n-1]
		} else {
			row = &termRow{}
		}
		r.Rows[hash] = row
	}
	row.used = r.frame
	return row, !ok
}

func (r *TermRows) End(onScreen int) {
	if len(r.Rows) <= 2*onScreen+32 {
		return
	}
	for hash, row := range r.Rows {
		if row.used != r.frame {
			delete(r.Rows, hash)
			row.Ops.Reset()
			row.Call = op.CallOp{}
			r.Spare = append(r.Spare, row)
		}
	}
}

func (r *TermRows) ForgetHidden(now time.Time) {
	if r.Rows != nil && now.Sub(r.DrawnAt) > TermRowsKeep {
		r.Rows, r.Spare = nil, nil
	}
}

func (v *TermPane) drawRows(u *WindowView, gtx layout.Context, snap term.Snapshot, rows *TermRows, find *findview.Finder, found *TermMarks, below bool) {
	rows.Begin(TermLook{
		shaper: u.Th.Shaper, CellW: v.CellW, CellH: v.CellH, ascent: v.Ascent,
		size: v.size, metric: gtx.Metric, scheme: v.sc,
		regular: u.TerminalFont(gtx, false), bold: u.TerminalFont(gtx, true), locale: gtx.Locale,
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
		var marks []TermMark
		if find != nil {
			if marks = found.Of(find, hash, cells); len(marks) > 0 {
				hash ^= found.gen * 0x9E3779B97F4A7C15
			}
			for _, m := range marks {
				u.CountFindShown(m.Current)
			}
		}
		rec, fresh := rows.Row(hash)
		if fresh {
			rgtx := gtx
			rgtx.Ops = &rec.Ops
			macro := op.Record(rgtx.Ops)
			v.drawRow(u, rgtx, cells, 0, marks)
			rec.Call = macro.Stop()
		}
		at := op.Offset(image.Pt(0, row*v.CellH)).Push(gtx.Ops)
		rec.Call.Add(gtx.Ops)
		v.wordAreas(u, gtx, cells)
		at.Pop()
	}
	rows.End(n)
}

func (v *TermPane) wordAreas(u *WindowView, gtx layout.Context, cells []term.Cell) {
	if len(u.TermWords) == 0 {
		return
	}
	var b strings.Builder
	for _, c := range cells {
		switch {
		case c.Continuation:
		case c.Text == "":
			b.WriteByte(' ')
		default:
			b.WriteString(c.Text)
		}
	}
	line := b.String()
	for _, w := range u.TermWords {
		from := 0
		for {
			at := strings.Index(line[from:], w)
			if at < 0 {
				break
			}
			col := utf8.RuneCountInString(line[:from+at])
			r := image.Rect(col*v.CellW, 0, (col+utf8.RuneCountInString(w))*v.CellW, v.CellH)
			cl := clip.Rect(r).Push(gtx.Ops)
			kit.SemanticArea(gtx, "term-word:"+w)
			cl.Pop()
			from += at + len(w)
		}
	}
}

func (v *TermPane) drawBlock(gtx layout.Context, b blockCell, y int, fg color.NRGBA) {
	cell := image.Rect(b.col*v.CellW, y, (b.col+1)*v.CellW, y+v.CellH)
	fg.A = uint8(int(fg.A) * int(b.block.Alpha) / 0xff)
	for _, r := range b.block.Rects[:b.block.N] {
		kit.FillRectAt(gtx, image.Rect(
			cell.Min.X+eighths(r.Min.X, v.CellW), cell.Min.Y+eighths(r.Min.Y, v.CellH),
			cell.Min.X+eighths(r.Max.X, v.CellW), cell.Min.Y+eighths(r.Max.Y, v.CellH),
		), fg)
	}
}

func (v *TermPane) drawBraille(gtx layout.Context, b brailleCell, y int, fg color.NRGBA) {
	cell := image.Rect(b.col*v.CellW, y, (b.col+1)*v.CellW, y+v.CellH)
	for i := range 8 {
		if b.dots&(1<<i) != 0 {
			kit.FillRectAt(gtx, BrailleDot(i, cell), fg)
		}
	}
}

func (v *TermPane) drawBox(gtx layout.Context, b boxCell, y int, fg color.NRGBA) {
	cell := image.Rect(b.col*v.CellW, y, (b.col+1)*v.CellW, y+v.CellH)
	light := BoxThickness(v.CellH)
	if b.box.Round {
		drawRoundCorner(gtx, b.box, cell, light, fg)
		return
	}
	for _, r := range BoxRects(b.box, cell, light) {
		kit.FillRectAt(gtx, r, fg)
	}
}
