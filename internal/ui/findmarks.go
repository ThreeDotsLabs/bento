package ui

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type findShown struct {
	matches, current int
}

func (u *UI) findFill(gtx layout.Context, r image.Rectangle, current bool) {
	if r.Empty() {
		return
	}
	if !current {
		u.findShown.matches++
		fillRectAt(gtx, r, theme.FindMatch)
		return
	}
	u.findShown.current++
	fillRectAt(gtx, r, theme.FindCurrent)
	frameRect(gtx, r, theme.Text)
}

func frameRect(gtx layout.Context, r image.Rectangle, c color.NRGBA) {
	if r.Dx() < 2 || r.Dy() < 2 {
		return
	}
	fillRectAt(gtx, image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+1), c)
	fillRectAt(gtx, image.Rect(r.Min.X, r.Max.Y-1, r.Max.X, r.Max.Y), c)
	fillRectAt(gtx, image.Rect(r.Min.X, r.Min.Y+1, r.Min.X+1, r.Max.Y-1), c)
	fillRectAt(gtx, image.Rect(r.Max.X-1, r.Min.Y+1, r.Max.X, r.Max.Y-1), c)
}

const (
	findTickH        unit.Dp = 2
	findCurrentTickH unit.Dp = 4
)

func findTicks(gtx layout.Context, size image.Point, n, current, total int, at func(i int) int) {
	if n == 0 || total <= 0 {
		return
	}
	lane := scrollLane(gtx, size)
	h := gtx.Dp(findTickH)
	last := -1
	for i := range n {
		y := min(at(i)*size.Y/total, size.Y-h)
		if y == last {
			continue
		}
		last = y
		fillRectAt(gtx, image.Rect(lane.Min.X, y, lane.Max.X, y+h), theme.FindMark)
	}
	if current < 0 || current >= n {
		return
	}
	ch := gtx.Dp(findCurrentTickH)
	y := min(at(current)*size.Y/total, size.Y-ch)
	r := image.Rect(lane.Min.X-lane.Dx(), y, size.X, y+ch)
	fillRectAt(gtx, r, theme.FindCurrent)
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	semanticArea(gtx, "find-tick-current")
}
