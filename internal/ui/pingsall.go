package ui

import (
	"fmt"
	"image"
	"time"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	pingHeadHeight  unit.Dp = 28
	pingDismissFade         = 150 * time.Millisecond
)

func pingsHeadWords(n int) string { return fmt.Sprintf("%d notifications", n) }

func (u *UI) DismissAllPings(now time.Time) {
	shown := u.ShownPings()
	if len(shown) == 0 {
		return
	}
	u.pingsLeaving, u.pingsLeavingAt = shown, now
	u.sink.Push(core.DismissPings{})
}

func (u *UI) pingHead(gtx layout.Context, n int, live bool) layout.Dimensions {
	label := "pings:head"
	if !live {
		label = "pings:leaving-head"
	}
	return kit.LabelledBox(label, func(gtx layout.Context) layout.Dimensions {
		sz := image.Pt(gtx.Constraints.Min.X, gtx.Dp(pingHeadHeight))
		r := gtx.Dp(asksheet.Radius)
		kit.FillRoundRect(gtx, sz, theme.Surface, r)
		u.Strokes.Rrect(gtx, image.Rectangle{Max: sz}, r, 1, theme.BorderLight)
		cgtx := gtx
		cgtx.Constraints = layout.Exact(sz)
		layout.Inset{Left: asksheet.ResultInset.Left, Right: asksheet.ResultInset.Right}.Layout(cgtx, func(gtx layout.Context) layout.Dimensions {
			return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, kit.LabelledBox(fmt.Sprintf("pings:count:%d", n), u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, pingsHeadWords(n)).Layout)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !live {
							return u.Label(theme.FontUI, theme.TextSizeNote, theme.Accent, "Dismiss All").Layout(gtx)
						}
						return u.BalloonLink(gtx, &u.pingDismissAll, "dismiss-all", "Dismiss All", func(gtx layout.Context) layout.Dimensions {
							return u.LinkSized(gtx, &u.pingDismissAll, "pings:dismiss-all", "Dismiss All", theme.TextSizeNote)
						})
					}),
				)
			})
		})
		return layout.Dimensions{Size: sz}
	})(gtx)
}

func (u *UI) layoutPingsLeaving(gtx layout.Context, top int) {
	if len(u.pingsLeaving) == 0 {
		return
	}
	left := u.pingsLeavingAt.Add(pingDismissFade).Sub(gtx.Now)
	if left <= 0 || u.reduceMotion {
		u.pingsLeaving = nil
		return
	}
	gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(16 * time.Millisecond)})
	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, float32(left)/float32(pingDismissFade)).Pop()
	kit.LabelledBox("pings:leaving", func(gtx layout.Context) layout.Dimensions {
		u.pingStack(gtx.Disabled(), top, u.pingsLeaving, false)
		return layout.Dimensions{Size: gtx.Constraints.Max}
	})(gtx)
}
