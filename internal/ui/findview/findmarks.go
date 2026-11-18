package findview

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type FindShown struct {
	Matches, Current int
}

func (u *FindView) FindFill(gtx layout.Context, r image.Rectangle, current bool) {
	if r.Empty() {
		return
	}
	if !current {
		u.FindShown.Matches++
		kit.FillRectAt(gtx, r, theme.FindMatch)
		return
	}
	u.FindShown.Current++
	kit.FillRectAt(gtx, r, theme.FindCurrent)
	FrameRect(gtx, r, theme.Text)
}

func FrameRect(gtx layout.Context, r image.Rectangle, c color.NRGBA) {
	if r.Dx() < 2 || r.Dy() < 2 {
		return
	}
	kit.FillRectAt(gtx, image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+1), c)
	kit.FillRectAt(gtx, image.Rect(r.Min.X, r.Max.Y-1, r.Max.X, r.Max.Y), c)
	kit.FillRectAt(gtx, image.Rect(r.Min.X, r.Min.Y+1, r.Min.X+1, r.Max.Y-1), c)
	kit.FillRectAt(gtx, image.Rect(r.Max.X-1, r.Min.Y+1, r.Max.X, r.Max.Y-1), c)
}

const (
	findTickH        unit.Dp = 2
	findCurrentTickH unit.Dp = 4
)

func FindTicks(gtx layout.Context, size image.Point, n, current, total int, at func(i int) int) {
	if n == 0 || total <= 0 {
		return
	}
	lane := kit.ScrollLane(gtx, size)
	h := gtx.Dp(findTickH)
	last := -1
	for i := range n {
		y := min(at(i)*size.Y/total, size.Y-h)
		if y == last {
			continue
		}
		last = y
		kit.FillRectAt(gtx, image.Rect(lane.Min.X, y, lane.Max.X, y+h), theme.FindMark)
	}
	if current < 0 || current >= n {
		return
	}
	ch := gtx.Dp(findCurrentTickH)
	y := min(at(current)*size.Y/total, size.Y-ch)
	r := image.Rect(lane.Min.X-lane.Dx(), y, size.X, y+ch)
	kit.FillRectAt(gtx, r, theme.FindCurrent)
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	kit.SemanticArea(gtx, "find-tick-current")
}
