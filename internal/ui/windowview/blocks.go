package windowview

import (
	"image"
	"unicode/utf8"
)

type block struct {
	Rects [3]image.Rectangle
	N     int
	Alpha uint8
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

func BlockElement(s string) (block, bool) {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 || n != len(s) {
		return block{}, false
	}
	b := block{Alpha: 0xff}
	add := func(x0, y0, x1, y1 int) {
		b.Rects[b.N] = image.Rect(x0, y0, x1, y1)
		b.N++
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
		b.Alpha = uint8(0x40 * (r - '░' + 1))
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

func eighths(n, size int) int {
	return (n*size + 4) / 8
}
