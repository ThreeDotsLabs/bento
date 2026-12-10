package codeview

import (
	"image"
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const CaretHintTime = 4 * time.Second

type caretHint struct {
	title, body string
	at          buffer.Pos
	until       time.Time
	version     uint64
	caret       buffer.Pos
	scrollX     int
	scrollY     int
}

func (u *CodeView) saidAtCaret(st *EditorState, at buffer.Pos, title, body string) {
	if st.paneID == "" || st.Buf == nil {
		u.editorSaid(title, body)
		return
	}
	if w := st.Buf.WordAt(at); !w.Empty() {
		at = w.Start
	}
	st.hint = &caretHint{title: title, body: body, at: at, until: u.Now().Add(CaretHintTime),
		version: st.Buf.Version(), caret: st.Caret(), scrollX: st.ScrollX, scrollY: st.ScrollY}
	u.WakeAt(st.hint.until)
}

func (st *EditorState) HintForTest() string {
	if st.hint == nil {
		return ""
	}
	return st.hint.title
}

func (st *EditorState) hintGone(now time.Time) bool {
	h := st.hint
	return !now.Before(h.until) || st.Buf == nil || st.Buf.Version() != h.version || st.Caret() != h.caret ||
		st.ScrollX != h.scrollX || st.ScrollY != h.scrollY
}

func (v *EditorPane) pointAt(st *EditorState, p buffer.Pos) image.Point {
	text := st.Buf.Line(p.Line)
	starts := st.RowStarts(p.Line)
	row := 0
	for i, s := range starts {
		if s <= p.Col {
			row = i
		}
	}
	cells := CellsBefore(text, p.Col) - CellsBefore(text, starts[row])
	x := st.GutterW - st.ScrollX + v.ColX(st.RowIndent(p.Line, row)+cells)
	y := v.LineTop(st, p.Line) - st.ScrollY + row*v.CellH
	return image.Pt(x, y)
}

func (v *EditorPane) drawHint(u *CodeView, gtx layout.Context, st *EditorState, size image.Point) {
	if st.hint == nil {
		return
	}
	if st.hintGone(gtx.Now) {
		st.hint = nil
		return
	}
	u.WakeAt(st.hint.until)
	h := st.hint
	rec := op.Record(gtx.Ops)
	mgtx := gtx
	mgtx.Constraints = layout.Constraints{Max: image.Pt(max(size.X-st.GutterW-gtx.Dp(8), gtx.Dp(120)), size.Y)}
	dims := u.Surface(mgtx, 4, u.Area("editor:hint", func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 4, Bottom: 4, Left: 9, Right: 9}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.Area("editor:hint:title", u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, h.title).Layout)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if h.body == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: 6}.Layout(gtx, u.Area("editor:hint:body", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, h.body).Layout))
				}),
			)
		})
	}))
	box := rec.Stop()
	word := v.pointAt(st, h.at)
	gap := gtx.Dp(4)
	y := word.Y - dims.Size.Y - gap
	if y < 0 {
		y = word.Y + v.CellH + gap
	}
	x := min(max(word.X, st.GutterW), size.X-dims.Size.X-gap)
	x = max(x, 0)
	off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	box.Add(gtx.Ops)
	off.Pop()
}
