package kit

import (
	"image"
	"math"
	"sync"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/widget/material"
	"golang.org/x/image/math/fixed"
)

type TextInk struct {
	Left, End, Width, XHeight float32
	Above, Below              float32
}

func InkOf(gtx layout.Context, l material.LabelStyle) TextInk {
	size := fixed.I(gtx.Sp(l.TextSize))
	ink := TextInk{XHeight: xHeight(l.Shaper, l.Font, size)}
	l.Shaper.LayoutString(text.Parameters{Font: l.Font, PxPerEm: size, MaxLines: 1, MaxWidth: math.MaxInt32 / 2, Locale: gtx.Locale}, l.Text)
	first := true
	for {
		g, ok := l.Shaper.NextGlyph()
		if !ok {
			break
		}
		ink.Width = max(ink.Width, fx(g.X+g.Advance))
		if g.Bounds.Empty() {
			continue
		}
		left, end := fx(g.X+g.Bounds.Min.X), fx(g.X+g.Bounds.Max.X)
		above, below := -fx(g.Bounds.Min.Y), fx(g.Bounds.Max.Y)
		if first {
			ink.Left, ink.Above, ink.Below, first = left, above, below, false
		}
		ink.End = max(ink.End, end)
		ink.Above, ink.Below = max(ink.Above, above), max(ink.Below, below)
	}
	return ink
}

type xHeightKey struct {
	f    font.Font
	size fixed.Int26_6
}

var (
	xHeightsMu sync.Mutex
	xHeights   = map[xHeightKey]float32{}
)

func xHeight(sh *text.Shaper, f font.Font, size fixed.Int26_6) float32 {
	k := xHeightKey{f, size}
	xHeightsMu.Lock()
	h, ok := xHeights[k]
	xHeightsMu.Unlock()
	if ok {
		return h
	}
	sh.LayoutString(text.Parameters{Font: f, PxPerEm: size, MaxLines: 1, MaxWidth: math.MaxInt32 / 2}, "x")
	for {
		g, ok := sh.NextGlyph()
		if !ok {
			break
		}
		h = max(h, -fx(g.Bounds.Min.Y))
	}
	xHeightsMu.Lock()
	xHeights[k] = h
	xHeightsMu.Unlock()
	return h
}

func fx(v fixed.Int26_6) float32 { return float32(v) / 64 }

func OnXMiddle(gtx layout.Context, l material.LabelStyle, h int) layout.Dimensions {
	return OnXMiddleOf(gtx, l, h, l.Layout)
}

func OnXMiddleOf(gtx layout.Context, l material.LabelStyle, h int, w layout.Widget) layout.Dimensions {
	return onXMiddle(gtx, l, h, 0, w)
}

func onXMiddle(gtx layout.Context, l material.LabelStyle, h int, below float32, w layout.Widget) layout.Dimensions {
	gtx.Constraints.Min.Y = 0
	m := op.Record(gtx.Ops)
	dims := w(gtx)
	call := m.Stop()
	if h <= 0 {
		h = dims.Size.Y
	}
	xh := xHeight(l.Shaper, l.Font, fixed.I(gtx.Sp(l.TextSize)))
	base := dims.Size.Y - dims.Baseline
	top := int(math.Round(float64(float32(h)/2+below+xh/2))) - base
	t := op.Offset(image.Pt(0, top)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	t.Pop()
	return layout.Dimensions{Size: image.Pt(dims.Size.X, h), Baseline: h - top - base}
}
