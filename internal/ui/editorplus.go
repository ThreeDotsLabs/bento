package ui

import (
	"fmt"
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const plusWidth unit.Dp = 22

type editorPlus struct {
	over     bool
	pos      image.Point
	dragging bool
	from, to int
}

func (v *editorPane) plusLine(u *UI, st *editorState) (int, bool) {
	p := &st.plus
	if p.dragging {
		return p.to, true
	}
	if !p.over || st.buf == nil || st.rev != "" || u.modal() != "" || st.inStrip(p.pos) {
		return 0, false
	}
	y := p.pos.Y + st.scrollY
	line := v.lineAt(st, y)
	if y >= v.lineTop(st, line)+v.lineHeight(st, line) {
		return 0, false
	}
	return line, true
}

func (st *editorState) plusMoved(pt image.Point) {
	st.plus.over, st.plus.pos = true, pt
}

func (v *editorPane) plusPress(u *UI, gtx layout.Context, st *editorState, pt image.Point) bool {
	st.plusMoved(pt)
	line, ok := v.plusLine(u, st)
	if !ok || pt.X >= gtx.Dp(plusWidth) {
		return false
	}
	st.plus.dragging, st.plus.from, st.plus.to = true, line, line
	return true
}

func (v *editorPane) plusDrag(st *editorState, pt image.Point) {
	st.plus.pos = pt
	st.plus.to = v.lineAt(st, pt.Y+st.scrollY)
	v.autoScrollTo(st, pt)
}

func (v *editorPane) plusRelease(u *UI, st *editorState) {
	p := &st.plus
	p.dragging = false
	first, last := min(p.from, p.to), max(p.from, p.to)
	if first == last {
		for _, s := range st.sels {
			if a, b := st.lineSpan(s); b > a && first >= a && first <= b {
				first, last = a, b
			}
		}
	}
	u.openEditorComposerOn(st, first, last)
	u.focusArea = areaPane
}

func (v *editorPane) commentLines(u *UI, st *editorState) (first, last int, ok bool) {
	if p := &st.plus; p.dragging {
		return min(p.from, p.to), max(p.from, p.to), true
	}
	if c := &u.review.composer; c.open && c.pane == st.paneID {
		return c.start - 1, c.end - 1, true
	}
	return 0, 0, false
}

func (v *editorPane) drawPlus(u *UI, gtx layout.Context, line, y int) {
	px, py := gtx.Dp(20), v.cellH-gtx.Dp(2)
	defer op.Offset(image.Pt(gtx.Dp(2), y+gtx.Dp(1))).Push(gtx.Ops).Pop()
	fillRoundRectAt(gtx, image.Rect(0, 0, px, py), theme.Accent, gtx.Dp(theme.Radius))
	pgtx := gtx
	pgtx.Constraints = layout.Exact(image.Pt(px, py))
	layout.Center.Layout(pgtx, func(gtx layout.Context) layout.Dimensions {
		return smallIconColour(gtx, u.icons.add, 14, theme.TextOnAccent)
	})
	defer clip.Rect{Max: image.Pt(px, py)}.Push(gtx.Ops).Pop()
	semanticArea(gtx, fmt.Sprintf("editor-plus:%d", line+1))
}

func (u *UI) openEditorComposerOn(st *editorState, first, last int) {
	if st.buf == nil {
		return
	}
	n := st.buf.LineCount()
	first, last = min(max(first, 0), n-1), min(max(last, 0), n-1)
	var quote []string
	for l := first; l <= last; l++ {
		quote = append(quote, st.buf.Line(l))
	}
	c, ok := u.placeComposer(composerState{ctx: core.ThreadContext{Kind: core.ContextFile}, path: st.path, start: first + 1, end: last + 1, side: core.SideNew, quote: quote, anchor: last, pane: st.paneID})
	if !ok {
		return
	}
	c.before, c.after = linesAround(func(no int) (string, bool) {
		if no < 1 || no > n {
			return "", false
		}
		return st.buf.Line(no - 1), true
	}, first+1, last+1)
}
