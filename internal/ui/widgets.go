package ui

import (
	"image"
	"image/color"

	"gioui.org/f32"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func f32Pt(x, y int) f32.Point { return f32.Pt(float32(x), float32(y)) }

func clipRect(gtx layout.Context, size image.Point) clip.Stack {
	return clip.Rect{Max: size}.Push(gtx.Ops)
}

func (u *UI) Dim(s string) material.LabelStyle {
	return u.Label(theme.FontUI, theme.TextSize, theme.TextDim, s)
}

func (u *UI) Dot(gtx layout.Context, s core.Status, none bool) layout.Dimensions {
	return u.DotSized(gtx, s, none, theme.Dot)
}

func (u *UI) DotSized(gtx layout.Context, s core.Status, none bool, size unit.Dp) layout.Dimensions {
	return u.dotPulsing(gtx, s, none, size, 0)
}

func (u *UI) dotPulsing(gtx layout.Context, s core.Status, none bool, size unit.Dp, level float32) layout.Dimensions {
	d := gtx.Dp(size)
	pt := image.Pt(d, d)
	c := theme.StatusPulse(s, level)
	if none {
		c = theme.TextFaint
	}
	if none || theme.StatusHollow(s) {
		u.Strokes.Ellipse(gtx, pt, 1.5, c)
	} else {
		kit.FillEllipse(gtx, image.Rectangle{Max: pt}, c)
	}
	if !none && theme.StatusPaused(s) {
		pauseBars(gtx, d)
	}
	return layout.Dimensions{Size: pt}
}

func pauseBars(gtx layout.Context, d int) {
	left, right := pauseBarRects(d)
	kit.FillRectAt(gtx, left, theme.Bg)
	kit.FillRectAt(gtx, right, theme.Bg)
}

func pauseBarRects(d int) (left, right image.Rectangle) {
	w, gap, h := max(d*3/20, 1), max(d/8, 1), d/2
	if (d-gap)%2 != 0 {
		gap++
	}
	if (d-h)%2 != 0 {
		h++
	}
	x, y := (d-2*w-gap)/2, (d-h)/2
	return image.Rect(x, y, x+w, y+h), image.Rect(x+w+gap, y, x+2*w+gap, y+h)
}

func (u *UI) PulsedDotWidget(s core.Status, none bool, level func(gtx layout.Context) float32) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return u.dotPulsing(gtx, s, none, theme.Dot, level(gtx))
	}
}

func (u *UI) DotWidget(s core.Status, none bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return u.Dot(gtx, s, none)
	}
}

func (u *UI) ClickRowIn(gtx layout.Context, c *widget.Clickable, id string, selected bool, area uiview.FocusArea, height unit.Dp, content layout.Widget) layout.Dimensions {
	return u.ClickRowInAt(gtx, c, id, selected, u.focusArea == area, height, content)
}

func (u *UI) Pill(gtx layout.Context, bg, fg color.NRGBA, s string) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			kit.FillRoundRect(gtx, gtx.Constraints.Min, bg, gtx.Constraints.Min.Y/2)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 7, Right: 7, Top: 2, Bottom: 2}.Layout(gtx,
				u.Label(theme.FontUIBold, theme.TextSizeSmall, fg, s).Layout)
		},
	)
}

func (u *UI) SetFiles(fsys files.FS) { u.fsys = fsys }

func (u *UI) Home() string {
	if u.fsys == nil {
		return ""
	}
	home, _ := u.fsys.UserHomeDir()
	return home
}
