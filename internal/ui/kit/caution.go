package kit

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"golang.org/x/exp/shiny/materialdesign/icons"

	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	CautionSize      unit.Dp = 15
	CautionSizeSmall unit.Dp = 12
)

var cautionIcon = MustIcon(ShieldOffIcon())

func CautionMark(gtx layout.Context, size unit.Dp) layout.Dimensions {
	dims := SmallIconColour(gtx, cautionIcon, size+2, theme.Caution)
	dims.Baseline = dims.Size.Y / 6
	return dims
}

func (u *Kit) Caution(gtx layout.Context, id string, size unit.Dp) layout.Dimensions {
	return LabelledBox("caution:"+id, func(gtx layout.Context) layout.Dimensions {
		return CautionMark(gtx, size)
	})(gtx)
}

func (u *Kit) CautionBefore(gtx layout.Context, id string, w layout.Widget) layout.Dimensions {
	return MarkBefore(gtx, CautionSizeSmall+2, func(gtx layout.Context) layout.Dimensions {
		return u.Caution(gtx, id, CautionSizeSmall)
	}, w)
}

func MarkBefore(gtx layout.Context, size unit.Dp, mark, w layout.Widget) layout.Dimensions {
	const gap unit.Dp = 5
	in := gtx.Dp(size) + gtx.Dp(gap)
	g := gtx
	g.Constraints.Max.X = max(0, g.Constraints.Max.X-in)
	g.Constraints.Min.X = 0
	rec := op.Record(gtx.Ops)
	dims := w(g)
	call := rec.Stop()
	h := dims.Size.Y
	if h > gtx.Dp(26) {
		h = gtx.Dp(16)
	}
	at := op.Offset(image.Pt(0, max(0, (h-gtx.Dp(size))/2))).Push(gtx.Ops)
	mark(gtx)
	at.Pop()
	st := op.Offset(image.Pt(in, 0)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	st.Pop()
	dims.Size.X += in
	dims.Size = gtx.Constraints.Constrain(dims.Size)
	return dims
}

var failIcon = MustIcon(icons.NavigationCancel)

func FailMark(gtx layout.Context, size int) layout.Dimensions {
	gtx.Constraints = layout.Exact(image.Pt(size, size))
	return DrawIcon(gtx, failIcon, theme.Danger)
}
