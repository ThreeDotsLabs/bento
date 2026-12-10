package kit

import (
	"image"
	"image/color"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func LookDark() bool { return theme.Bg.R < 0x80 }

func TrackFill() color.NRGBA {
	if LookDark() {
		return theme.Mix(theme.Surface, theme.Bg, 0.6)
	}
	return theme.Mix(theme.Surface, theme.SurfaceRaised, 0.6)
}

func OnFill() color.NRGBA {
	return theme.Mix(theme.Surface, theme.SelectedInactive, 0.35)
}

func RaisedFill() color.NRGBA {
	if LookDark() {
		return theme.Mix(theme.Surface, theme.SurfaceRaised, 0.55)
	}
	return theme.Mix(theme.Surface, theme.Bg, 0.55)
}

func BarCapsuleFill() color.NRGBA {
	if !LookDark() {
		return theme.Mix(theme.Surface, theme.Bg, 0.85)
	}
	return RaisedFill()
}

const stripDrop = 0.065

func StripTrackFill() color.NRGBA {
	if !LookDark() {
		return theme.Mix(theme.Surface, color.NRGBA{A: 0xff}, stripDrop)
	}
	return TrackFill()
}

func BarSearchFill() color.NRGBA {
	if !LookDark() {
		return StripTrackFill()
	}
	return BarCapsuleFill()
}

func RimFace(gtx layout.Context, r image.Rectangle, radius int, fill color.NRGBA) {
	RimFaceEdge(gtx, r, radius, fill, RimEdge(fill))
}

func RimFaceEdge(gtx layout.Context, r image.Rectangle, radius int, fill, edge color.NRGBA) {
	radius = min(radius, min(r.Dx(), r.Dy())/2)
	FillRoundRectAt(gtx, r, edge, radius)
	FillRoundRectAt(gtx, r.Inset(1), fill, max(radius-1, 0))
}

func RimEdge(fill color.NRGBA) color.NRGBA {
	if LookDark() {
		return theme.Mix(fill, theme.Text, 0.07)
	}
	return theme.Mix(fill, theme.Text, 0.05)
}

type shadowDepth struct {
	spread, fall float32
	steps        int
	dark, light  uint8
}

var (
	shadowWindow = shadowDepth{spread: 26, fall: 10, steps: 13, dark: 0x07, light: 0x03}
	shadowMenu   = shadowDepth{spread: 14, fall: 5, steps: 8, dark: 0x06, light: 0x03}
	shadowTip    = shadowDepth{spread: 8, fall: 2, steps: 5, dark: 0x06, light: 0x03}
)

func SoftShadow(gtx layout.Context, r image.Rectangle, radius int, d shadowDepth) {}

func MenuShadow(gtx layout.Context, r image.Rectangle, radius int) {
	SoftShadow(gtx, r, radius, shadowMenu)
}

func SurfaceEdge() color.NRGBA {
	if LookDark() {
		return theme.Mix(theme.Popup, theme.Text, 0.11)
	}
	return theme.Mix(theme.Popup, theme.Text, 0.16)
}

func GroupFill() color.NRGBA {
	return theme.Mix(theme.Popup, theme.Text, groupStep)
}

const groupStep = 0.065

func GroupHair() color.NRGBA {
	return theme.Mix(GroupFill(), theme.Text, 0.10)
}

func PaneColumnFill() color.NRGBA {
	return theme.Mix(theme.Bg, theme.Surface, 0.5)
}

func RowContentInset(gtx layout.Context) int {
	return gtx.Dp(4)
}
