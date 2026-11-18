package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"time"

	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const DemoBandDp unit.Dp = 72

const demoNextDp unit.Dp = 112

type DemoCaption struct {
	N, Of      int
	Head, Line string
	Playing    bool
	NextIn     float32
	Hint       bool
	HintAge    time.Duration
}

type DemoBandDrawn struct {
	Band, Next, Back, Hint image.Rectangle
	Cut                    bool
}

func (u *UI) DemoBand() DemoBandDrawn { return u.demo.band }

const demoHintWords = "Press → or click anywhere"

func (u *UI) LayoutDemoBand(gtx layout.Context, band image.Rectangle, c DemoCaption, mode DemoMode, reduce bool) DemoAction {
	act := DemoNone
	if u.demo.back.Clicked(gtx) {
		act = DemoBack
	}
	if u.demo.next.Clicked(gtx) {
		act = DemoNext
	}
	drawn := DemoBandDrawn{Band: band}
	defer op.Offset(band.Min).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(band.Size())
	size := band.Size()
	paint.FillShape(gtx.Ops, theme.Bg, clip.Rect{Max: size}.Op())
	paint.FillShape(gtx.Ops, theme.Border, clip.Rect{Max: image.Pt(size.X, gtx.Dp(1))}.Op())
	if mode != DemoDriving {
		area := clip.Rect{Max: size}.Push(gtx.Ops)
		event.Op(gtx.Ops, &u.demo.catch)
		area.Pop()
	}
	pad := gtx.Dp(theme.Pad * 2)
	words := "Next →"
	if c.N == c.Of {
		words = "Finish →"
	}
	place := func(at image.Point, w layout.Widget) layout.Dimensions {
		m := op.Record(gtx.Ops)
		g := gtx
		g.Constraints = layout.Constraints{Max: size}
		d := w(g)
		call := m.Stop()
		defer op.Offset(image.Pt(at.X, at.Y-d.Size.Y/2)).Push(gtx.Ops).Pop()
		call.Add(gtx.Ops)
		return d
	}
	mid := size.Y / 2
	nextW := gtx.Dp(demoNextDp)
	m := op.Record(gtx.Ops)
	g := gtx
	g.Constraints = layout.Exact(image.Pt(nextW, u.ButtonHeight(gtx, kit.ButtonRegular)))
	nd := u.ButtonWith(g, &u.demo.next, "btn:demo-next", kit.ButtonPrimary, kit.ButtonRegular, func(on color.NRGBA) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, u.Label(theme.FontUIMedium, kit.ButtonText(kit.ButtonRegular), on, words).Layout)
		}
	})
	nextCall := m.Stop()
	nextAt := image.Pt(size.X-pad-nd.Size.X, mid-nd.Size.Y/2)
	if !c.Playing && c.NextIn > 0 {
		t := op.Offset(nextAt).Push(gtx.Ops)
		o := paint.PushOpacity(gtx.Ops, clamp01(c.NextIn))
		nextCall.Add(gtx.Ops)
		o.Pop()
		t.Pop()
	}
	m = op.Record(gtx.Ops)
	g = gtx
	g.Constraints = layout.Constraints{Max: size}
	bd := u.Button(g, &u.demo.back, "btn:demo-back", "← Back", false)
	backCall := m.Stop()
	backAt := image.Pt(nextAt.X-gtx.Dp(theme.PadSmall)-bd.Size.X, mid-bd.Size.Y/2)
	t := op.Offset(backAt).Push(gtx.Ops)
	backCall.Add(gtx.Ops)
	t.Pop()
	nd2 := place(image.Pt(pad, mid), func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUIMedium, theme.TextSizeTitle, theme.TextDim, fmt.Sprintf("%d / %d", c.N, c.Of))
		l.MaxLines = 1
		return l.Layout(gtx)
	})
	left := pad + max(nd2.Size.X, gtx.Dp(44)) + gtx.Dp(theme.Pad)
	room := backAt.X - gtx.Dp(theme.Pad*2) - left
	drawn.Cut = u.TextWidth(gtx, theme.FontUIBold, theme.TextSizeDisplay, c.Head) > room || u.TextWidth(gtx, theme.FontUI, theme.TextSizeTitle, c.Line) > room
	place(image.Pt(left, mid), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(room, 0)
		head := u.Label(theme.FontUIBold, theme.TextSizeDisplay, theme.Text, c.Head)
		line := u.Label(theme.FontUI, theme.TextSizeTitle, theme.TextDim, c.Line)
		head.MaxLines, line.MaxLines = 1, 1
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.Area("demo-band:head", head.Layout)),
			kit.Vspace(2),
			layout.Rigid(u.Area("demo-band:line", line.Layout)),
		)
	})
	if !c.Playing && c.NextIn > 0 {
		drawn.Next = image.Rectangle{Min: nextAt, Max: nextAt.Add(nd.Size)}.Add(band.Min)
	}
	drawn.Back = image.Rectangle{Min: backAt, Max: backAt.Add(bd.Size)}.Add(band.Min)
	nextBox := image.Rectangle{Min: nextAt, Max: nextAt.Add(nd.Size)}
	if c.Hint {
		drawn.Hint = u.demoHint(gtx, nextBox, c.HintAge, reduce).Add(band.Min)
	}
	u.demo.band = drawn
	return act
}

const (
	demoHintRing unit.Dp = 10
	demoHintGap  unit.Dp = 8
)

func (u *UI) demoHint(gtx layout.Context, next image.Rectangle, age time.Duration, reduce bool) image.Rectangle {
	if !reduce {
		ph := math.Mod(age.Seconds(), 1.1) / 1.1
		grow := float32(gtx.Dp(demoHintRing)) * float32(ph)
		r := image.Rectangle{Min: next.Min.Sub(image.Pt(int(grow), int(grow))), Max: next.Max.Add(image.Pt(int(grow), int(grow)))}
		rad := gtx.Dp(theme.Radius) + int(grow)
		paint.FillShape(gtx.Ops, withAlpha(theme.Accent, uint8(180*(1-ph))),
			clip.Stroke{Path: clip.UniformRRect(r, rad).Path(gtx.Ops), Width: float32(gtx.Dp(2))}.Op())
	}
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	m := op.Record(gtx.Ops)
	dims := layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(g,
		u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.TextOnAccent, demoHintWords).Layout)
	call := m.Stop()
	at := image.Pt(next.Max.X-dims.Size.X, -gtx.Dp(demoHintGap)-dims.Size.Y)
	m = op.Record(gtx.Ops)
	t := op.Offset(at).Push(gtx.Ops)
	kit.FillRoundRectAt(gtx, image.Rectangle{Max: dims.Size}, theme.Accent, gtx.Dp(theme.Radius))
	call.Add(gtx.Ops)
	t.Pop()
	op.Defer(gtx.Ops, m.Stop())
	return image.Rectangle{Min: at, Max: at.Add(dims.Size)}
}
