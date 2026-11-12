package ui

import (
	"image"
	"image/color"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	ovScrollFade unit.Dp = 28
	ovScrollBar  unit.Dp = 4
	ovBarLinger          = time.Second
	ovBarFade            = 300 * time.Millisecond
)

func barAlpha(u *UI, now, at time.Time) float32 {
	if at.IsZero() {
		return 0
	}
	switch d := now.Sub(at); {
	case d < ovBarLinger:
		u.wakeAt(at.Add(ovBarLinger))
		return 1
	case d < ovBarLinger+ovBarFade:
		u.wakeAt(now)
		return 1 - float32(d-ovBarLinger)/float32(ovBarFade)
	}
	return 0
}

func scrollCues(gtx layout.Context, r image.Rectangle, scroll, content int, name string, bar float32) {
	if scroll+r.Dy() < content {
		fade := image.Rect(r.Min.X, r.Max.Y-gtx.Dp(ovScrollFade), r.Max.X, r.Max.Y)
		bg := theme.Bg
		clear := color.NRGBA{R: bg.R, G: bg.G, B: bg.B}
		func() {
			defer clip.Rect(fade).Push(gtx.Ops).Pop()
			paint.LinearGradientOp{Stop1: f32.Pt(0, float32(fade.Min.Y)), Color1: clear, Stop2: f32.Pt(0, float32(fade.Max.Y)), Color2: bg}.Add(gtx.Ops)
			paint.PaintOp{}.Add(gtx.Ops)
		}()
		labelledBoxAt(gtx, fade, name+"-fade")
	}
	if bar <= 0 {
		return
	}
	defer paint.PushOpacity(gtx.Ops, bar).Pop()
	bw := gtx.Dp(ovScrollBar)
	track := image.Rect(r.Max.X-bw, r.Min.Y, r.Max.X, r.Max.Y)
	fillRoundRectAt(gtx, track, theme.Border, bw/2)
	h := max(track.Dy()*r.Dy()/max(content, 1), gtx.Dp(20))
	y := track.Min.Y + (track.Dy()-h)*scroll/max(content-r.Dy(), 1)
	thumb := image.Rect(track.Min.X, y, track.Max.X, y+h)
	fillRoundRectAt(gtx, thumb, theme.TextFaint, bw/2)
	labelledBoxAt(gtx, thumb, name+"-bar")
}

func labelledBoxAt(gtx layout.Context, r image.Rectangle, id string) {
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(r.Size())
	labelledBox(id, nothing)(gtx)
}
