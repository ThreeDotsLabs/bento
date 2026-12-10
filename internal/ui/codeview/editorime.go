package codeview

import (
	"image"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/vim"
)

func (v *EditorPane) imeTakes(u *CodeView, st *EditorState) bool {
	if st.Buf == nil || st.locked() || st.Rendered {
		return false
	}
	if !v.vimOn(u) {
		return true
	}
	if st.vim.engine == nil {
		return false
	}
	mode := st.vim.engine.Mode()
	return mode == vim.Insert || mode == vim.CmdLine
}

func (st *EditorState) imeCmdLine(text string) string {
	return text + st.ime.Preedit
}

func (v *EditorPane) imeLayout(u *CodeView, gtx layout.Context, st *EditorState, f fontFont, textX, first, last, minX, maxX int) {
	st.ime.Takes(gtx, st.Focused, v.imeTakes(u, st))
	if st.Buf == nil || len(st.Sels) == 0 {
		return
	}
	head := st.Caret()
	if head.Line < first || head.Line > last {
		return
	}
	cx, cy := v.caretXY(st, head)
	x, y := textX+cx, cy-st.ScrollY
	st.ime.Tell(gtx, &st.Tag, key.Caret{Pos: f32.Pt(float32(x), float32(y+v.CellH)), Ascent: float32(v.CellH)})
	pre := st.ime.Preedit
	if pre == "" {
		return
	}
	if active, _, _ := st.cmdLine(); active {
		return
	}
	at := preeditEdges(pre, x, v.ColX)
	box := image.Rect(x, y, at[len(at)-1], y+v.CellH).Intersect(image.Rect(minX, y, maxX, y+v.CellH))
	if box.Empty() {
		return
	}
	defer clip.Rect(box).Push(gtx.Ops).Pop()
	kit.SemanticArea(gtx, "editor:preedit")
	kit.FillRectAt(gtx, box, theme.Bg)
	v.drawRun(u, gtx, f, x, y, theme.Text, pre)
	drawPreeditMarks(gtx, &st.ime, at, box, y, v.CellH)
}

func preeditEdges(pre string, x int, colX func(cells int) int) []int {
	var at []int
	cells := 0
	for rest := pre; rest != ""; {
		glyph, w, next := uiview.Cluster(rest)
		for range glyph {
			at = append(at, x+colX(cells))
		}
		cells += w
		rest = next
	}
	return append(at, x+colX(cells))
}

func drawPreeditMarks(gtx layout.Context, m *kit.IME, at []int, box image.Rectangle, y, cellH int) {
	line := max(gtx.Dp(1), 1)
	kit.FillRectAt(gtx, image.Rect(box.Min.X, box.Max.Y-line, box.Max.X, box.Max.Y), theme.Text)
	c := m.Cursor
	if c.Start < 0 || c.End < 0 {
		return
	}
	lo, hi := min(c.Start, c.End, len(at)-1), min(max(c.Start, c.End), len(at)-1)
	if lo != hi {
		kit.FillRectAt(gtx, image.Rect(at[lo], box.Max.Y-2*line, at[hi], box.Max.Y), theme.Text)
		return
	}
	cw := gtx.Dp(1.5)
	bar := min(at[lo], box.Max.X-cw)
	kit.FillRectAt(gtx, image.Rect(bar, y+1, bar+cw, y+cellH-1), theme.Accent)
}
