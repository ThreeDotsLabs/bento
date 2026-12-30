package uiview

import (
	"image"
	"image/color"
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
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"golang.org/x/image/math/fixed"
)

type CellRun struct {
	Glyphs    []text.Glyph
	Ligatures bool
}

func (c *CellRun) Place(sh *text.Shaper, params text.Parameters, s string, cols []int, cellW int, stems *theme.StemTable) {
	sh.LayoutString(params, s)
	c.Glyphs = c.Glyphs[:0]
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
		c.Glyphs = append(c.Glyphs, g)
	}
}

func (c *CellRun) Draw(gtx layout.Context, sh *text.Shaper, f font.Font, size unit.Sp, fg color.NRGBA, s string, cols []int, cellW, maxW int, stems *theme.StemTable, at image.Point) {
	if maxW <= 0 {
		maxW = 1 << 24
	}
	c.Place(sh, text.Parameters{
		Font:        f,
		PxPerEm:     fixed.I(gtx.Sp(size)),
		MaxLines:    1,
		MaxWidth:    maxW,
		Locale:      gtx.Locale,
		NoLigatures: !c.Ligatures,
	}, s, cols, cellW, stems)
	if len(c.Glyphs) == 0 {
		return
	}
	first := c.Glyphs[0]
	origin := f32.Pt(float32(at.X)+float32(first.X)/64, float32(at.Y))
	move := op.Affine(f32.AffineId().Offset(origin)).Push(gtx.Ops)
	outline := clip.Outline{Path: sh.Shape(c.Glyphs)}.Op().Push(gtx.Ops)
	move.Pop()
	paint.ColorOp{Color: fg}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	outline.Pop()
	if AsciiOnly(s) {
		return
	}
	if call := sh.Bitmaps(c.Glyphs); call != (op.CallOp{}) {
		move := op.Affine(f32.AffineId().Offset(origin)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		move.Pop()
	}
}

func LabelRun(gtx layout.Context, at image.Point, cols []int, cellW, height int, s string) {
	n := len(s)
	if len(cols) > 0 {
		n = cols[len(cols)-1] + 1
	}
	defer clip.Rect(image.Rect(at.X, at.Y, at.X+n*cellW, at.Y+height)).Push(gtx.Ops).Pop()
	semantic.LabelOp(s).Add(gtx.Ops)
}

func AppendRuneCols(dst []int, text string) []int {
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
		glyph, width, tail := Cluster(rest)
		for range glyph {
			dst = append(dst, col)
		}
		col += width
		rest = tail
	}
	return dst
}

func Blended(gtx layout.Context, f font.Font, size unit.Sp, dark bool, thickness int) font.Font {
	return theme.InkFont(f, gtx.Sp(size), dark, thickness)
}
