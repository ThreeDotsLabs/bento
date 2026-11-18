package ui

import (
	"image"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"golang.org/x/image/math/fixed"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) LinkedText(gtx layout.Context, id, s, page string, click *widget.Clickable, linkID string, size unit.Sp, ink kit.Colour) layout.Dimensions {
	i := -1
	if page != "" && click != nil {
		i = strings.LastIndex(s, page)
	}
	if i < 0 {
		l := u.Label(theme.FontUI, size, ink, s)
		l.MaxLines = 0
		return kit.LabelledBox(id, l.Layout)(gtx)
	}
	before, after := strings.TrimRight(s[:i], " "), s[i+len(page):]
	maxW := gtx.Constraints.Max.X
	gtx.Constraints.Min = image.Point{}
	var dims layout.Dimensions
	right, base := 0, 0
	if before != "" {
		l := u.Label(theme.FontUI, size, ink, before)
		l.MaxLines = 0
		dims = kit.LabelledBox(id, l.Layout)(gtx)
		right, base = u.lastLine(gtx, size, before, maxW)
	}
	rec := op.Record(gtx.Ops)
	link := u.LinkSized(gtx, click, linkID, page, size)
	linkCall := rec.Stop()
	var tail layout.Dimensions
	rec = op.Record(gtx.Ops)
	if after != "" {
		tail = u.Label(theme.FontUI, size, ink, after).Layout(gtx)
	}
	tailCall := rec.Stop()
	linkBase := link.Size.Y - link.Baseline
	gap := gtx.Sp(size) / 4
	x, top := 0, dims.Size.Y
	if before != "" && right+gap+link.Size.X+tail.Size.X <= maxW {
		x, top = right+gap, base-linkBase
	}
	off := op.Offset(image.Pt(x, top)).Push(gtx.Ops)
	linkCall.Add(gtx.Ops)
	off.Pop()
	off = op.Offset(image.Pt(x+link.Size.X, top+linkBase-(tail.Size.Y-tail.Baseline))).Push(gtx.Ops)
	tailCall.Add(gtx.Ops)
	off.Pop()
	size2 := image.Pt(max(dims.Size.X, x+link.Size.X+tail.Size.X), max(dims.Size.Y, top+link.Size.Y))
	return layout.Dimensions{Size: size2, Baseline: size2.Y - (top + linkBase)}
}

func (u *UI) lastLine(gtx layout.Context, size unit.Sp, s string, maxW int) (right, baseline int) {
	sh := u.Th.Shaper
	sh.LayoutString(text.Parameters{Font: theme.FontUI, PxPerEm: fixed.I(gtx.Sp(size)), MaxWidth: maxW, Locale: gtx.Locale}, s)
	var last text.Glyph
	for g, ok := sh.NextGlyph(); ok; g, ok = sh.NextGlyph() {
		last = g
	}
	return (last.X + last.Advance).Ceil(), int(last.Y)
}
