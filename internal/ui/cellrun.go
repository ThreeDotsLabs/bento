package ui

import (
	"math"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/unit"
	"golang.org/x/image/math/fixed"

	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) CellWidth(gtx layout.Context, f font.Font, size unit.Sp) int {
	sh := u.Th.Shaper
	sh.LayoutString(text.Parameters{Font: f, PxPerEm: fixed.I(gtx.Sp(size)), MaxLines: 1, MaxWidth: 1 << 24, Locale: gtx.Locale}, "M")
	var advance fixed.Int26_6
	for g, ok := sh.NextGlyph(); ok; g, ok = sh.NextGlyph() {
		advance += g.Advance
	}
	return max(advance.Round(), 1)
}

func (u *UI) CellHeight(gtx layout.Context, f font.Font, size unit.Sp) (height, baseline int) {
	sh := u.Th.Shaper
	sh.LayoutString(text.Parameters{Font: f, PxPerEm: fixed.I(gtx.Sp(size)), MaxLines: 1, MaxWidth: 1 << 24, Locale: gtx.Locale}, "M")
	var ascent, descent fixed.Int26_6
	for g, ok := sh.NextGlyph(); ok; g, ok = sh.NextGlyph() {
		ascent, descent = g.Ascent, g.Descent
	}
	face := float64(ascent+descent) / 64
	height = max(int(math.Round(face)), 1)
	fromBottom := int(math.Round(float64(descent)/64 - (float64(height)-face)/2))
	return height, height - fromBottom
}

func (u *UI) StemTable(gtx layout.Context, f font.Font, size unit.Sp) *theme.StemTable {
	return u.stems.For(f, fixed.I(gtx.Sp(size)))
}
