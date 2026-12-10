package windowview

import (
	"image"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"

	"github.com/ThreeDotsLabs/bento/internal/term"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (v *TermPane) imeTell(gtx layout.Context, st *TermTag, inset int) {
	st.ime.Tell(gtx, &st.Tag, key.Caret{
		Pos:    f32.Pt(float32(inset+st.cursorCol*v.CellW), float32(inset+(st.cursorRow+1)*v.CellH)),
		Ascent: float32(v.CellH),
	})
}

func (v *TermPane) drawPreedit(u *WindowView, gtx layout.Context, snap term.Snapshot, st *TermTag) {
	pre := st.ime.Preedit
	start := snap.CursorCol
	if total := uiview.Cells(pre); start+total > snap.Cols {
		start = max(snap.Cols-total, 0)
	}
	v.runCols = v.runCols[:0]
	col := start
	var at []int
	for rest := pre; rest != ""; {
		glyph, w, next := uiview.Cluster(rest)
		for range glyph {
			v.runCols = append(v.runCols, col)
			at = append(at, col*v.CellW)
		}
		col += w
		rest = next
	}
	at = append(at, col*v.CellW)

	y := snap.CursorRow * v.CellH
	box := image.Rect(start*v.CellW, y, min(col, snap.Cols)*v.CellW, y+v.CellH)
	area := clip.Rect(box).Push(gtx.Ops)
	kit.SemanticArea(gtx, "term-preedit:"+string(v.paneOf(st)))
	area.Pop()
	kit.FillRectAt(gtx, box, v.sc.BG)
	v.drawRun(u, gtx, u.TerminalFont(gtx, false), v.sc.FG, pre, y)

	line := max(gtx.Dp(1), 1)
	kit.FillRectAt(gtx, image.Rect(box.Min.X, box.Max.Y-line, box.Max.X, box.Max.Y), v.sc.FG)
	c := st.ime.Cursor
	if c.Start < 0 || c.End < 0 {
		return
	}
	lo, hi := min(c.Start, c.End, len(at)-1), min(max(c.Start, c.End), len(at)-1)
	if lo != hi {
		kit.FillRectAt(gtx, image.Rect(at[lo], box.Max.Y-2*line, at[hi], box.Max.Y), v.sc.FG)
		return
	}
	x := min(at[lo], box.Max.X-line)
	kit.FillRectAt(gtx, image.Rect(x, y, x+line, y+v.CellH), v.sc.Cursor)
}
