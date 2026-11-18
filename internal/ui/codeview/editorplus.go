package codeview

import (
	"fmt"
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const plusWidth unit.Dp = 22

type editorPlus struct {
	over     bool
	pos      image.Point
	dragging bool
	from, to int
}

func (v *EditorPane) plusLine(u *CodeView, st *EditorState) (int, bool) {
	p := &st.plus
	if p.dragging {
		return p.to, true
	}
	if !p.over || st.Buf == nil || st.rev != "" || u.Modal() != "" || st.inStrip(p.pos) {
		return 0, false
	}
	y := p.pos.Y + st.ScrollY
	line := v.lineAt(st, y)
	if y >= v.LineTop(st, line)+v.lineHeight(st, line) {
		return 0, false
	}
	return line, true
}

func (st *EditorState) plusMoved(pt image.Point) {
	st.plus.over, st.plus.pos = true, pt
}

func (v *EditorPane) plusPress(u *CodeView, gtx layout.Context, st *EditorState, pt image.Point) bool {
	st.plusMoved(pt)
	line, ok := v.plusLine(u, st)
	if !ok || pt.X >= gtx.Dp(plusWidth) {
		return false
	}
	st.plus.dragging, st.plus.from, st.plus.to = true, line, line
	return true
}

func (v *EditorPane) plusDrag(st *EditorState, pt image.Point) {
	st.plus.pos = pt
	st.plus.to = v.lineAt(st, pt.Y+st.ScrollY)
	v.autoScrollTo(st, pt)
}

func (v *EditorPane) plusRelease(u *CodeView, st *EditorState) {
	p := &st.plus
	p.dragging = false
	first, last := min(p.from, p.to), max(p.from, p.to)
	if first == last {
		for _, s := range st.Sels {
			if a, b := st.lineSpan(s); b > a && first >= a && first <= b {
				first, last = a, b
			}
		}
	}
	u.openEditorComposerOn(st, first, last)
	u.SetFocusArea(uiview.AreaPane)
}

func (v *EditorPane) commentLines(u *CodeView, st *EditorState) (first, last int, ok bool) {
	if p := &st.plus; p.dragging {
		return min(p.from, p.to), max(p.from, p.to), true
	}
	if c := &u.ReviewRef().Composer; c.Open && c.Pane == st.paneID {
		return c.Start - 1, c.End - 1, true
	}
	return 0, 0, false
}

func (v *EditorPane) drawPlus(u *CodeView, gtx layout.Context, line, y int) {
	px, py := gtx.Dp(20), v.CellH-gtx.Dp(2)
	defer op.Offset(image.Pt(gtx.Dp(2), y+gtx.Dp(1))).Push(gtx.Ops).Pop()
	kit.FillRoundRectAt(gtx, image.Rect(0, 0, px, py), theme.Accent, gtx.Dp(theme.Radius))
	pgtx := gtx
	pgtx.Constraints = layout.Exact(image.Pt(px, py))
	layout.Center.Layout(pgtx, func(gtx layout.Context) layout.Dimensions {
		return kit.SmallIconColour(gtx, u.Icons().Add, 14, theme.TextOnAccent)
	})
	defer clip.Rect{Max: image.Pt(px, py)}.Push(gtx.Ops).Pop()
	kit.SemanticArea(gtx, fmt.Sprintf("editor-plus:%d", line+1))
}

func (u *CodeView) openEditorComposerOn(st *EditorState, first, last int) {
	if st.Buf == nil {
		return
	}
	n := st.Buf.LineCount()
	first, last = min(max(first, 0), n-1), min(max(last, 0), n-1)
	var quote []string
	for l := first; l <= last; l++ {
		quote = append(quote, st.Buf.Line(l))
	}
	c, ok := u.PlaceComposer(ComposerState{Ctx: core.ThreadContext{Kind: core.ContextFile}, Path: st.Path, Start: first + 1, End: last + 1, Side: core.SideNew, Quote: quote, Anchor: last, Pane: st.paneID})
	if !ok {
		return
	}
	c.Before, c.After = linesAround(func(no int) (string, bool) {
		if no < 1 || no > n {
			return "", false
		}
		return st.Buf.Line(no - 1), true
	}, first+1, last+1)
}
