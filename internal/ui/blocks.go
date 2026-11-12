package ui

import (
	"image"
	"image/color"
	"unicode/utf8"

	"gioui.org/layout"
)

type block struct {
	rects [3]image.Rectangle
	n     int
	alpha uint8
}

type blockCell struct {
	col   int
	block block
}

const (
	quadUL = 1 << iota
	quadUR
	quadLL
	quadLR
)

var quadrants = map[rune]int{
	'▖': quadLL,
	'▗': quadLR,
	'▘': quadUL,
	'▙': quadUL | quadLL | quadLR,
	'▚': quadUL | quadLR,
	'▛': quadUL | quadUR | quadLL,
	'▜': quadUL | quadUR | quadLR,
	'▝': quadUR,
	'▞': quadUR | quadLL,
	'▟': quadUR | quadLL | quadLR,
}

func blockElement(s string) (block, bool) {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 || n != len(s) {
		return block{}, false
	}
	b := block{alpha: 0xff}
	add := func(x0, y0, x1, y1 int) {
		b.rects[b.n] = image.Rect(x0, y0, x1, y1)
		b.n++
	}
	switch {
	case r == '▀':
		add(0, 0, 8, 4)
	case r >= '▁' && r <= '█':
		add(0, 8-int(r-'▀'), 8, 8)
	case r >= '▉' && r <= '▏':
		add(0, 0, 8-int(r-'█'), 8)
	case r == '▐':
		add(4, 0, 8, 8)
	case r >= '░' && r <= '▓':
		add(0, 0, 8, 8)
		b.alpha = uint8(0x40 * (r - '░' + 1))
	case r == '▔':
		add(0, 0, 8, 1)
	case r == '▕':
		add(7, 0, 8, 8)
	case r >= '▖' && r <= '▟':
		q := quadrants[r]
		if q&quadUL != 0 {
			add(0, 0, 4, 4)
		}
		if q&quadUR != 0 {
			add(4, 0, 8, 4)
		}
		if q&(quadLL|quadLR) == quadLL|quadLR {
			add(0, 4, 8, 8)
		} else if q&quadLL != 0 {
			add(0, 4, 4, 8)
		} else if q&quadLR != 0 {
			add(4, 4, 8, 8)
		}
	default:
		return block{}, false
	}
	return b, true
}

func (v *termPane) drawBlock(gtx layout.Context, b blockCell, y int, fg color.NRGBA) {
	cell := image.Rect(b.col*v.cellW, y, (b.col+1)*v.cellW, y+v.cellH)
	fg.A = uint8(int(fg.A) * int(b.block.alpha) / 0xff)
	for _, r := range b.block.rects[:b.block.n] {
		fillRectAt(gtx, image.Rect(
			cell.Min.X+eighths(r.Min.X, v.cellW), cell.Min.Y+eighths(r.Min.Y, v.cellH),
			cell.Min.X+eighths(r.Max.X, v.cellW), cell.Min.Y+eighths(r.Max.Y, v.cellH),
		), fg)
	}
}

func eighths(n, size int) int {
	return (n*size + 4) / 8
}
