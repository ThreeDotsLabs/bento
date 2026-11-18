package uiview

import (
	"image"
	"image/color"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func ScrollbarDelta(gtx layout.Context, sb *widget.Scrollbar, axis layout.Axis, track image.Rectangle, start, end float32) float32 {
	gtx.Constraints = layout.Exact(track.Size())
	sb.Update(gtx, axis, start, end)
	return sb.ScrollDistance()
}

func LayoutScrollbar(gtx layout.Context, sb *widget.Scrollbar, axis layout.Axis, track image.Rectangle, start, end float32) {
	if !(start > 0 || end < 1) || track.Empty() {
		return
	}
	defer op.Offset(track.Min).Push(gtx.Ops).Pop()
	size := track.Size()
	area := clip.Rect{Max: size}
	defer area.Push(gtx.Ops).Pop()
	sb.AddDrag(gtx.Ops)
	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	defer area.Push(gtx.Ops).Pop()
	sb.AddTrack(gtx.Ops)
	pointer.CursorDefault.Add(gtx.Ops)

	long := axis.Convert(size).X
	cross := axis.Convert(size).Y
	a := int(start * float32(long))
	l := max(int((end-start)*float32(long)), gtx.Dp(20))
	a = min(a, long-l)
	thick := gtx.Dp(6)
	colour := theme.BorderLight
	if sb.Dragging() || sb.TrackHovered() {
		thick, colour = gtx.Dp(8), theme.TextFaint
	}
	thick = min(thick, cross-2)
	r := image.Rectangle{Min: axis.Convert(image.Pt(a, cross-thick-2)), Max: axis.Convert(image.Pt(a+l, cross-2))}
	kit.FillRoundRectAt(gtx, r, colour, thick/2)
}

const scrollMarkMin unit.Dp = 3

func ScrollMark(gtx layout.Context, size image.Point, y0, y1 int, c color.NRGBA, label string) {
	lane := kit.ScrollLane(gtx, size)
	y1 = max(y1, y0+gtx.Dp(scrollMarkMin))
	if y1 > size.Y {
		y0, y1 = max(0, y0-(y1-size.Y)), size.Y
	}
	r := image.Rect(lane.Min.X, y0, lane.Max.X, y1)
	kit.FillRectAt(gtx, r, c)
	st := clip.Rect(r).Push(gtx.Ops)
	kit.SemanticArea(gtx, label)
	st.Pop()
}
