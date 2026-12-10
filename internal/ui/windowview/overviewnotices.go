package windowview

import (
	"image"
	"math"
	"strconv"

	"gioui.org/layout"
	"gioui.org/op"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (v *OverviewView) notices(u *WindowView, gtx layout.Context, area image.Rectangle) {
	if u.State().InFront() == "" {
		v.noticesShown = false
	}
	inCard := u.State().InFront() != "" && !v.noticesShown
	for _, p := range u.ShownPings() {
		if p.Until.IsZero() {
			continue
		}
		if inCard && !v.heldBack[p.ID] {
			if v.heldBack == nil {
				v.heldBack = map[core.ID]bool{}
			}
			v.heldBack[p.ID] = true
			u.Sink().Push(core.HoverPing{ID: p.ID, Hover: true, Back: true, At: gtx.Now})
		}
	}
	if inCard {
		return
	}
	v.letNoticesGo(u)
	defer op.Offset(area.Min).Push(gtx.Ops).Pop()
	ngtx := gtx
	ngtx.Constraints = layout.Exact(area.Size())
	u.LayoutPings(ngtx, 0)
}

func (v *OverviewView) letNoticesGo(u *WindowView) {
	for id := range v.heldBack {
		u.Sink().Push(core.HoverPing{ID: id, Back: true, At: u.Now()})
		delete(v.heldBack, id)
	}
}

type ovNoticeWords struct {
	n         int
	count, id string
	tip       string
}

func (v *OverviewView) noticesBell(u *WindowView, gtx layout.Context) layout.Dimensions {
	if u.State().InFront() == "" {
		return layout.Dimensions{}
	}
	n := 0
	for i := range u.State().Pings {
		if u.State().Pings[i].Shown {
			n++
		}
	}
	if n == 0 {
		return layout.Dimensions{}
	}
	if v.noticesBtn.Clicked(gtx) {
		v.noticesShown = !v.noticesShown
		if v.noticesShown {
			v.letNoticesGo(u)
		}
	}
	w := &v.noticeWords
	if w.count == "" || w.n != n {
		w.n, w.count, w.id = n, strconv.Itoa(n), "overview:notices-count:"+strconv.Itoa(n)
		w.tip = kit.Plural(n, "notice waits", "notices wait") + " behind the card: click to show them, or put the cards down"
	}
	tip := w.tip
	if v.noticesShown {
		tip = "Showing " + kit.Plural(n, "notice", "notices") + " over the card: click to hold them back"
	}
	return u.TipWith(gtx, "overview:notices", tip, "", kit.TipBelowEnd, func(gtx layout.Context) layout.Dimensions {
		c := &v.noticesBtn
		return u.Ringed(gtx, c, kit.RingPill, func(gtx layout.Context) layout.Dimensions {
			return c.Layout(gtx, kit.Labelled("overview:notices", func(gtx layout.Context) layout.Dimensions {
				ink := theme.TextDim
				if v.noticesShown || c.Hovered() {
					ink = theme.Text
				}
				h, s := gtx.Dp(ovPillH), gtx.Dp(theme.IconToolbar)
				count := u.Label(theme.FontUIMedium, theme.TextSize, ink, w.count)
				ci := kit.InkOf(gtx, count)
				left := (h - s) / 2
				room := float32(left) + bellInk().MinX*float32(s)
				right := max(int(math.Round(float64(room-(ci.Width-ci.End)))), 0)
				gtx.Constraints.Min = image.Point{}
				m := op.Record(gtx.Ops)
				in := layout.Inset{Left: gtx.Metric.PxToDp(left), Right: gtx.Metric.PxToDp(right)}
				dims := in.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return ovIcon(gtx, u.Icons().Bell, bellInk(), theme.IconToolbar, ink)
						}),
						kit.Hspace(theme.PadSmall),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return kit.OnXMiddleOf(gtx, count, h, u.Area(w.id, count.Layout))
						}),
					)
				})
				call := m.Stop()
				if held := u.Held(c, "overview:notices"); held || c.Hovered() {
					kit.FillRoundRect(gtx, dims.Size, kit.ToolFill(false, held), dims.Size.Y/2)
				}
				call.Add(gtx.Ops)
				return dims
			}))
		})
	})
}
