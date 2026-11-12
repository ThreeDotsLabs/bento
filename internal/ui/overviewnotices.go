package ui

import (
	"image"
	"strconv"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (v *overviewView) notices(u *UI, gtx layout.Context, area image.Rectangle) {
	if u.state.InFront() == "" {
		v.noticesShown = false
	}
	inCard := u.state.InFront() != "" && !v.noticesShown
	for _, p := range u.shownPings() {
		if p.Until.IsZero() {
			continue
		}
		if inCard && !v.heldBack[p.ID] {
			if v.heldBack == nil {
				v.heldBack = map[core.ID]bool{}
			}
			v.heldBack[p.ID] = true
			u.sink.Push(core.HoverPing{ID: p.ID, Hover: true, Back: true, At: gtx.Now})
		}
	}
	if inCard {
		return
	}
	v.letNoticesGo(u)
	defer op.Offset(area.Min).Push(gtx.Ops).Pop()
	ngtx := gtx
	ngtx.Constraints = layout.Exact(area.Size())
	u.layoutPings(ngtx, 0)
}

func (v *overviewView) letNoticesGo(u *UI) {
	for id := range v.heldBack {
		u.sink.Push(core.HoverPing{ID: id, Back: true, At: u.now})
		delete(v.heldBack, id)
	}
}

type ovNoticeWords struct {
	n         int
	count, id string
	tip       string
}

func (v *overviewView) noticesBell(u *UI, gtx layout.Context) layout.Dimensions {
	if u.state.InFront() == "" {
		return layout.Dimensions{}
	}
	n := 0
	for i := range u.state.Pings {
		if u.state.Pings[i].Shown {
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
		w.tip = plural(n, "notice waits", "notices wait") + " behind the card: click to show them, or put the cards down"
	}
	tip := w.tip
	if v.noticesShown {
		tip = "Showing " + plural(n, "notice", "notices") + " over the card: click to hold them back"
	}
	return layout.Inset{Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.tipWith(gtx, "overview:notices", tip, "", tipBelowEnd, func(gtx layout.Context) layout.Dimensions {
			return u.quietControl(gtx, &v.noticesBtn, "overview:notices", func(gtx layout.Context) layout.Dimensions {
				ink := theme.TextDim
				if v.noticesShown || v.noticesBtn.Hovered() {
					ink = theme.Text
				}
				return layout.Inset{Left: 4, Right: 4, Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return smallIconColour(gtx, u.icons.bell, 16, ink) }),
						hspace(4),
						layout.Rigid(u.area(w.id, u.label(theme.FontUIMedium, theme.TextSize, ink, w.count).Layout)),
					)
				})
			})
		})
	})
}
