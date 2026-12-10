package codeview

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (v *DiffPane) imeFrame(u *CodeView, gtx layout.Context) {
	e := v.ed()
	st := e.St
	if st == nil {
		return
	}
	st.ime.Takes(gtx, st.Focused, e.ready() && e.code.imeTakes(u, st))
}

func (v *DiffPane) drawPreedit(u *CodeView, gtx layout.Context, side core.ThreadSide, l *gitdiff.Line, height, from, to int) {
	e := v.ed()
	if !e.takes(side, l) || !e.St.Focused || len(e.St.Sels) == 0 {
		return
	}
	st := e.St
	head := st.Caret()
	if head.Line != l.NewNo-1 || head.Col < from || to >= 0 && head.Col >= to {
		return
	}
	x := v.ColX(cellsOfRunes(l.Text, head.Col))
	area := clip.Rect{}.Push(gtx.Ops)
	event.Op(gtx.Ops, &st.Tag)
	area.Pop()
	st.ime.Tell(gtx, &st.Tag, key.Caret{Pos: f32pt(x, height), Ascent: float32(height)})
	pre := st.ime.Preedit
	if pre == "" {
		return
	}
	at := preeditEdges(pre, x, v.ColX)
	box := image.Rect(x, 0, at[len(at)-1], height)
	defer clip.Rect(box).Push(gtx.Ops).Pop()
	kit.SemanticArea(gtx, "diff:preedit")
	kit.FillRectAt(gtx, box, theme.Bg)
	v.drawCells(u, gtx, u.DiffFont(gtx, false), theme.Text, pre, x, box.Dx(), height)
	drawPreeditMarks(gtx, &st.ime, at, box, 0, height)
}
