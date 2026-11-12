package ui

import (
	"image"
	"image/color"
	"math"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"golang.org/x/image/math/fixed"

	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type cellRun struct {
	glyphs []text.Glyph
}

func (c *cellRun) place(sh *text.Shaper, params text.Parameters, s string, cols []int, cellW int, stems *theme.StemTable) {
	sh.LayoutString(params, s)
	c.glyphs = c.glyphs[:0]
	r, clusterStart := 0, true
	rest := s
	var shift fixed.Int26_6
	for g, ok := sh.NextGlyph(); ok; g, ok = sh.NextGlyph() {
		if clusterStart && (len(cols) == 0 || r < len(cols)) {
			col := r
			if len(cols) > 0 {
				col = cols[r]
			}
			shift = fixed.I(col*cellW) - g.X
			if stems != nil && g.Flags&text.FlagTruncator == 0 {
				first, _ := utf8.DecodeRuneInString(rest)
				shift += stems.Shift(first)
			}
		}
		g.X += shift
		clusterStart = g.Flags&text.FlagClusterBreak != 0
		if clusterStart {
			r += int(g.Runes)
			if stems != nil {
				for range g.Runes {
					_, size := utf8.DecodeRuneInString(rest)
					rest = rest[size:]
				}
			}
		}
		c.glyphs = append(c.glyphs, g)
	}
}

func (c *cellRun) draw(gtx layout.Context, sh *text.Shaper, f font.Font, size unit.Sp, fg color.NRGBA, s string, cols []int, cellW, maxW int, stems *theme.StemTable, at image.Point) {
	if maxW <= 0 {
		maxW = 1 << 24
	}
	c.place(sh, text.Parameters{
		Font:     f,
		PxPerEm:  fixed.I(gtx.Sp(size)),
		MaxLines: 1,
		MaxWidth: maxW,
		Locale:   gtx.Locale,
	}, s, cols, cellW, stems)
	if len(c.glyphs) == 0 {
		return
	}
	first := c.glyphs[0]
	origin := f32.Pt(float32(at.X)+float32(first.X)/64, float32(at.Y))
	move := op.Affine(f32.AffineId().Offset(origin)).Push(gtx.Ops)
	outline := clip.Outline{Path: sh.Shape(c.glyphs)}.Op().Push(gtx.Ops)
	move.Pop()
	paint.ColorOp{Color: fg}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	outline.Pop()
	if asciiOnly(s) {
		return
	}
	if call := sh.Bitmaps(c.glyphs); call != (op.CallOp{}) {
		move := op.Affine(f32.AffineId().Offset(origin)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		move.Pop()
	}
}

func labelRun(gtx layout.Context, at image.Point, cols []int, cellW, height int, s string) {
	n := len(s)
	if len(cols) > 0 {
		n = cols[len(cols)-1] + 1
	}
	defer clip.Rect(image.Rect(at.X, at.Y, at.X+n*cellW, at.Y+height)).Push(gtx.Ops).Pop()
	semantic.LabelOp(s).Add(gtx.Ops)
}

func appendRuneCols(dst []int, text string) []int {
	ascii := true
	for i := 0; i < len(text); i++ {
		if text[i] >= utf8.RuneSelf {
			ascii = false
			break
		}
	}
	if ascii {
		return dst
	}
	col := 0
	for rest := text; rest != ""; {
		glyph, width, tail := cluster(rest)
		for range glyph {
			dst = append(dst, col)
		}
		col += width
		rest = tail
	}
	return dst
}

func blended(gtx layout.Context, f font.Font, size unit.Sp, dark bool, thickness int) font.Font {
	return theme.InkFont(f, gtx.Sp(size), dark, thickness)
}

func (u *UI) cellWidth(gtx layout.Context, f font.Font, size unit.Sp) int {
	sh := u.th.Shaper
	sh.LayoutString(text.Parameters{Font: f, PxPerEm: fixed.I(gtx.Sp(size)), MaxLines: 1, MaxWidth: 1 << 24, Locale: gtx.Locale}, "M")
	var advance fixed.Int26_6
	for g, ok := sh.NextGlyph(); ok; g, ok = sh.NextGlyph() {
		advance += g.Advance
	}
	return max(advance.Round(), 1)
}

func (u *UI) cellHeight(gtx layout.Context, f font.Font, size unit.Sp) (height, baseline int) {
	sh := u.th.Shaper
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

func (u *UI) stemTable(gtx layout.Context, f font.Font, size unit.Sp) *theme.StemTable {
	return u.stems.For(f, fixed.I(gtx.Sp(size)))
}
