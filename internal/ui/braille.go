package ui

import (
	"image"
	"image/color"
	"unicode/utf8"

	"gioui.org/layout"
)

type brailleCell struct {
	col  int
	dots uint8
}

func brailleDots(s string) (uint8, bool) {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 || n != len(s) || r < 0x2800 || r > 0x28ff {
		return 0, false
	}
	return uint8(r - 0x2800), true
}

func brailleDot(i int, cell image.Rectangle) image.Rectangle {
	col, row := 0, i
	switch {
	case i == 6:
		row = 3
	case i == 7:
		col, row = 1, 3
	case i >= 3:
		col, row = 1, i-3
	}
	w, h := cell.Dx(), cell.Dy()
	side := max(1, min(w/4, h/8))
	x := cell.Min.X + ((2*col+1)*w-2*side+2)/4
	y := cell.Min.Y + ((2*row+1)*h-4*side+4)/8
	return image.Rect(x, y, x+side, y+side)
}

func (v *termPane) drawBraille(gtx layout.Context, b brailleCell, y int, fg color.NRGBA) {
	cell := image.Rect(b.col*v.cellW, y, (b.col+1)*v.cellW, y+v.cellH)
	for i := range 8 {
		if b.dots&(1<<i) != 0 {
			fillRectAt(gtx, brailleDot(i, cell), fg)
		}
	}
}
