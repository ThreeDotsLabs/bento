package settingsview

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const scrollEdgeIn unit.Dp = 12

func (u *SettingsView) scrollEdge(gtx layout.Context, l *layout.List, wall unit.Dp) {
	u.goesOn(gtx, "settings:goes-on", l, image.Pt(gtx.Constraints.Max.X-gtx.Dp(pageGutter), gtx.Constraints.Max.Y), theme.Popup)
	p := l.Position
	if p.First == 0 && p.Offset <= 0 {
		return
	}
	ink := settingsLine()
	if in := gtx.Dp(scrollEdgeIn); p.First == 0 && p.Offset < in {
		ink.A = uint8(int(ink.A) * p.Offset / in)
	}
	kit.FillRectAt(gtx, image.Rect(-gtx.Dp(pageSide), 0, gtx.Constraints.Max.X+gtx.Dp(wall), max(gtx.Dp(1), 1)), ink)
}

const scrollFade unit.Dp = 28

func (u *SettingsView) goesOn(gtx layout.Context, id string, l *layout.List, size image.Point, ground color.NRGBA) {
	u.ListFades(l, scrollFade)
	if !l.Position.BeforeEnd {
		return
	}
	h := min(gtx.Dp(scrollFade), size.Y/3)
	r := image.Rect(0, size.Y-h, size.X, size.Y)
	clear := ground
	clear.A = 0
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	semantic.LabelOp(id).Add(gtx.Ops)
	paint.LinearGradientOp{Stop1: f32.Pt(0, float32(r.Min.Y)), Color1: clear, Stop2: f32.Pt(0, float32(r.Max.Y)), Color2: ground}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}
