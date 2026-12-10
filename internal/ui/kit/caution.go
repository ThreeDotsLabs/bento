package kit

import (
	"image"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	CautionSize      unit.Dp = 15
	CautionSizeSmall unit.Dp = 12
)

func CautionMark(gtx layout.Context, size unit.Dp) layout.Dimensions {
	h := gtx.Dp(size)
	w := h * 9 / 8
	FillCached(gtx, FillKey{Size: image.Pt(w, h), Tri: FillTriUp}, theme.Caution)
	bar := max(h/8, 1)
	x := (w - bar) / 2
	FillRectAt(gtx, image.Rect(x, h*38/100, x+bar, h*66/100), theme.CautionInk)
	dot := max(h*12/100, bar)
	dx := (w - dot) / 2
	FillEllipse(gtx, image.Rect(dx, h*74/100, dx+dot, h*74/100+dot), theme.CautionInk)
	return layout.Dimensions{Size: image.Pt(w, h)}
}

func (u *Kit) Caution(gtx layout.Context, id string, size unit.Dp) layout.Dimensions {
	return LabelledBox("caution:"+id, func(gtx layout.Context) layout.Dimensions {
		return CautionMark(gtx, size)
	})(gtx)
}

func (u *Kit) CautionBefore(gtx layout.Context, id string, w layout.Widget) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			defer op.Offset(image.Pt(0, gtx.Dp(1))).Push(gtx.Ops).Pop()
			return u.Caution(gtx, id, CautionSizeSmall)
		}),
		Hspace(5),
		layout.Rigid(w),
	)
}

func WarningTriangle(gtx layout.Context, size int) layout.Dimensions {
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(f32.Pt(float32(size)/2, 2))
	p.LineTo(f32.Pt(float32(size-2), float32(size-3)))
	p.LineTo(f32.Pt(2, float32(size-3)))
	p.Close()
	paint.FillShape(gtx.Ops, theme.Danger, clip.Outline{Path: p.End()}.Op())
	FillRectAt(gtx, image.Rect(size/2-1, size/3, size/2+1, size*2/3), theme.TextOnAccent)
	FillRectAt(gtx, image.Rect(size/2-1, size*2/3+3, size/2+1, size*2/3+5), theme.TextOnAccent)
	return layout.Dimensions{Size: image.Pt(size, size)}
}
