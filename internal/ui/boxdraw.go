package ui

import (
	"image"
	"image/color"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

type boxCell struct {
	col int
	box box
}

type box struct {
	arms  [4]uint8
	round bool
}

const (
	armUp = iota
	armRight
	armDown
	armLeft
)

var boxArms = [...]string{
	"0101", "0202", "1010", "2020", "", "", "", "",
	"", "", "", "", "0110", "0210", "0120", "0220",
	"0011", "0012", "0021", "0022", "1100", "1200", "2100", "2200",
	"1001", "1002", "2001", "2002", "1110", "1210", "2110", "1120",
	"2120", "2210", "1220", "2220", "1011", "1012", "2011", "1021",
	"2021", "2012", "1022", "2022", "0111", "0112", "0211", "0212",
	"0121", "0122", "0221", "0222", "1101", "1102", "1201", "1202",
	"2101", "2102", "2201", "2202", "1111", "1112", "1211", "1212",
	"2111", "1121", "2121", "2112", "2211", "1122", "1221", "2212",
	"1222", "2122", "2221", "2222",
}

var halfArms = [...]string{
	"0001", "1000", "0100", "0010", "0002", "2000", "0200", "0020",
	"0201", "1020", "0102", "2010",
}

func boxLine(s string) (box, bool) {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 || n != len(s) {
		return box{}, false
	}
	var digits string
	round := false
	switch {
	case r >= 0x2500 && r <= 0x254b:
		digits = boxArms[r-0x2500]
	case r >= 0x2574 && r <= 0x257f:
		digits = halfArms[r-0x2574]
	case r == '╭':
		digits, round = "0110", true
	case r == '╮':
		digits, round = "0011", true
	case r == '╯':
		digits, round = "1001", true
	case r == '╰':
		digits, round = "1100", true
	}
	if digits == "" {
		return box{}, false
	}
	b := box{round: round}
	for i := range b.arms {
		b.arms[i] = digits[i] - '0'
	}
	return b, true
}

func boxThickness(cellH int) int {
	return max(1, (cellH+9)/18)
}

func band(size, t int) int {
	return (size - t) / 2
}

func boxRects(b box, cell image.Rectangle, light int) []image.Rectangle {
	w, h := cell.Dx(), cell.Dy()
	weight := func(a int) int { return int(b.arms[a]) * light }
	tv := max(weight(armUp), weight(armDown))
	th := max(weight(armLeft), weight(armRight))
	var rects []image.Rectangle
	horizontal := func(x0, x1, t int) {
		y := cell.Min.Y + band(h, t)
		rects = append(rects, image.Rect(cell.Min.X+x0, y, cell.Min.X+x1, y+t))
	}
	vertical := func(y0, y1, t int) {
		x := cell.Min.X + band(w, t)
		rects = append(rects, image.Rect(x, cell.Min.Y+y0, x+t, cell.Min.Y+y1))
	}
	reach := func(size, cross, t int) (int, int) {
		if cross == 0 {
			cross = t
		}
		x := band(size, cross)
		return x, x + cross
	}
	if l, r := weight(armLeft), weight(armRight); l > 0 && l == r {
		horizontal(0, w, l)
	} else {
		if l > 0 {
			_, x1 := reach(w, tv, l)
			horizontal(0, x1, l)
		}
		if r > 0 {
			x0, _ := reach(w, tv, r)
			horizontal(x0, w, r)
		}
	}
	if u, d := weight(armUp), weight(armDown); u > 0 && u == d {
		vertical(0, h, u)
	} else {
		if u > 0 {
			_, y1 := reach(h, th, u)
			vertical(0, y1, u)
		}
		if d > 0 {
			y0, _ := reach(h, th, d)
			vertical(y0, h, d)
		}
	}
	return rects
}

func (v *termPane) drawBox(gtx layout.Context, b boxCell, y int, fg color.NRGBA) {
	cell := image.Rect(b.col*v.cellW, y, (b.col+1)*v.cellW, y+v.cellH)
	light := boxThickness(v.cellH)
	if b.box.round {
		drawRoundCorner(gtx, b.box, cell, light, fg)
		return
	}
	for _, r := range boxRects(b.box, cell, light) {
		fillRectAt(gtx, r, fg)
	}
}

func drawRoundCorner(gtx layout.Context, b box, cell image.Rectangle, t int, fg color.NRGBA) {
	w, h := cell.Dx(), cell.Dy()
	cx := float32(cell.Min.X+band(w, t)) + float32(t)/2
	cy := float32(cell.Min.Y+band(h, t)) + float32(t)/2
	hx, sx := float32(cell.Min.X), float32(-1)
	if b.arms[armRight] > 0 {
		hx, sx = float32(cell.Max.X), 1
	}
	vy, sy := float32(cell.Min.Y), float32(-1)
	if b.arms[armDown] > 0 {
		vy, sy = float32(cell.Max.Y), 1
	}
	r := float32(min(w, h)) / 2
	const k = 0.5523
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(f32.Pt(hx, cy))
	p.LineTo(f32.Pt(cx+sx*r, cy))
	p.CubeTo(
		f32.Pt(cx+sx*r*(1-k), cy),
		f32.Pt(cx, cy+sy*r*(1-k)),
		f32.Pt(cx, cy+sy*r),
	)
	p.LineTo(f32.Pt(cx, vy))
	paint.FillShape(gtx.Ops, fg, clip.Stroke{Path: p.End(), Width: float32(t)}.Op())
}
