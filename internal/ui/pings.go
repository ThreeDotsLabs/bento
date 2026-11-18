package ui

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	pingWidth   unit.Dp = 320
	pingEdge    unit.Dp = 12
	pingGap     unit.Dp = 8
	pingsShown          = 3
	pingFadeOut         = 300 * time.Millisecond
)

func (u *UI) pingButtons(id core.ID) *shipview.PingButtons {
	if u.pingBtns == nil {
		u.pingBtns = map[core.ID]*shipview.PingButtons{}
	}
	b, ok := u.pingBtns[id]
	if !ok {
		b = &shipview.PingButtons{}
		u.pingBtns[id] = b
	}
	return b
}

func (u *UI) ShownPings() []core.Ping {
	var out []core.Ping
	for i := len(u.state.Pings) - 1; i >= 0; i-- {
		if p := u.state.Pings[i]; p.Shown {
			out = append(out, p)
		}
	}
	return out
}

func (u *UI) LayoutPings(gtx layout.Context, top int) {
	if u.popup.Kind == uiview.PopupHistory || u.Quiet {
		return
	}
	shown := u.ShownPings()
	if u.pingDismissAll.Clicked(gtx) {
		u.DismissAllPings(gtx.Now)
		shown = nil
	}
	for id := range u.pingBtns {
		if !u.hasPing(id) {
			delete(u.pingBtns, id)
		}
	}
	u.layoutPingsLeaving(gtx, top)
	if len(shown) == 0 {
		return
	}
	u.pingStack(gtx, top, shown, true)
}

func (u *UI) pingStack(gtx layout.Context, top int, shown []core.Ping, live bool) {
	total := len(shown)
	folded := 0
	if len(shown) > pingsShown {
		shown, folded = shown[:pingsShown], len(shown)-pingsShown
	}
	if live {
		for _, p := range shown {
			u.pingInput(gtx, p)
		}
		if u.pingMore.Clicked(gtx) {
			u.OpenHistory()
		}
	}
	size := gtx.Constraints.Max
	w := min(gtx.Dp(pingWidth), size.X-2*gtx.Dp(pingEdge))
	if w <= 0 {
		return
	}
	x := size.X - w - gtx.Dp(pingEdge)
	y := top + gtx.Dp(pingEdge)
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, size.Y)}
	if total >= 2 {
		st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		dims := u.pingHead(cgtx, total, live)
		st.Pop()
		y += dims.Size.Y + gtx.Dp(pingGap)
	}
	for i, p := range shown {
		alpha := u.pingAlpha(gtx, p)
		if alpha <= 0 {
			continue
		}
		w := min(gtx.Dp(u.pingWidthOf(p)), size.X-2*gtx.Dp(pingEdge))
		x := size.X - w - gtx.Dp(pingEdge)
		cgtx := gtx
		cgtx.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, size.Y)}
		m := op.Record(gtx.Ops)
		fade := paint.PushOpacity(gtx.Ops, alpha)
		dims := u.pingNotice(cgtx, p)
		fade.Pop()
		call := m.Stop()
		if u.PingsBottom > 0 && y+dims.Size.Y > u.PingsBottom-gtx.Dp(pingGap) {
			folded += len(shown) - i
			break
		}
		st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		st.Pop()
		y += dims.Size.Y + gtx.Dp(pingGap)
		if !live {
			continue
		}
		u.pingsDrawn = append(u.pingsDrawn, p.ID)
		b := u.pingButtons(p.ID)
		if hovered := b.Open.Hovered(); hovered != b.Hovered && (!p.Until.IsZero() || p.Held) {
			b.Hovered = hovered
			u.sink.Push(core.HoverPing{ID: p.ID, Hover: hovered, At: gtx.Now})
		}
	}
	if folded > 0 {
		st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		u.pingMoreRow(cgtx, folded)
		st.Pop()
	}
}

func (u *UI) TakeDrawnNotices() []core.ID {
	ids := u.pingsDrawn
	u.pingsDrawn = u.pingsDrawn[len(u.pingsDrawn):]
	return ids
}

func (u *UI) hasPing(id core.ID) bool {
	for _, p := range u.state.Pings {
		if p.ID == id && p.Shown {
			return true
		}
	}
	return false
}

func (u *UI) pingInput(gtx layout.Context, p core.Ping) {
	b := u.pingButtons(p.ID)
	if b.Close.Clicked(gtx) {
		b.Open.Clicked(gtx)
		u.sink.Push(core.DismissPing{ID: p.ID})
		u.sink.Push(core.SeeHistoryOf{Stack: p.Stack(), CardID: p.CardID})
		return
	}
	if b.Settings.Clicked(gtx) {
		b.Open.Clicked(gtx)
		u.OpenSettingsOn(uiview.PagePulls, "news")
		return
	}
	if p.Kind == core.PingShell && u.shellPingInput(gtx, p) {
		return
	}
	if b.Send.Clicked(gtx) {
		b.Open.Clicked(gtx)
		u.sink.Push(core.DismissPing{ID: p.ID})
		u.sink.Push(core.SeeHistoryOf{Stack: p.Stack(), CardID: p.CardID})
		u.PrNoticeGo(p.PR)
		return
	}
	if b.Unmute.Clicked(gtx) {
		b.Open.Clicked(gtx)
		u.sink.Push(core.MuteNotifications{})
		return
	}
	if !b.Show.Clicked(gtx) && !b.Open.Clicked(gtx) {
		return
	}
	u.sink.Push(core.DismissPing{ID: p.ID})
	u.sink.Push(core.SeeHistoryOf{Stack: p.Stack(), CardID: p.CardID})
	switch {
	case p.News == core.NewsAway, p.Kind == core.PingMute:
		u.OpenHistory()
	case !p.PR.IsZero():
		u.OpenPRKey(p.PR, p.Title, p.Focus)
	case p.URL != "":
		u.OpenPage(p.URL)
	case p.AgentID != "":
		u.GoToAgent(p.AgentID)
	case p.Concierge:
		u.ShowConcierge()
	case p.Kind == core.PingUsage:
		u.OpenUsagePopup()
	case p.PaneID != "":
		u.GoToPane(p.PaneID)
	}
}

func (u *UI) pingAlpha(gtx layout.Context, p core.Ping) float32 {
	if p.Held || p.Until.IsZero() || u.reduceMotion {
		return 1
	}
	left := p.Until.Sub(gtx.Now)
	if left > pingFadeOut {
		gtx.Execute(op.InvalidateCmd{At: p.Until.Add(-pingFadeOut)})
		return 1
	}
	gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(16 * time.Millisecond)})
	return max(float32(left)/float32(pingFadeOut), 0)
}

func (u *UI) pingNotice(gtx layout.Context, p core.Ping) layout.Dimensions {
	if p.Kind == core.PingShell && p.Shell != nil {
		return u.shellNotice(gtx, p)
	}
	b := u.pingButtons(p.ID)
	id := string(p.ID)
	what := theme.TextDim
	if p.Kind == core.PingInput || p.Kind == core.PingApproval {
		what = theme.StatusColor(core.Blocked)
	}
	beside := p.Where
	lines := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 16, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.pingWhat(gtx, p, what)
		})
	})}
	if p.Kind == core.PingPR {
		beside = ""
		if !p.PR.IsZero() {
			beside = shipview.PrNumber(p.PR)
		}
		lines = u.PrNoticeLines(p)
		if send, ok := u.PrNoticeSend(p); ok {
			lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.PrNoticeActions(gtx, b, id, send) }))
		}
		if p.Foot {
			lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.PrNoticeFoot(gtx, &b.Settings, id) }))
		}
	}
	if p.Kind == core.PingMute {
		beside = ""
		lines = u.muteNoticeLines(p, b)
	}
	title := u.Label(theme.FontUIBold, theme.TextSize, theme.Text, p.Title)
	title.MaxLines = 1
	return b.Open.Layout(gtx, kit.Labelled("ping:"+id, func(gtx layout.Context) layout.Dimensions {
		return u.Surface(gtx, 8, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 10, Bottom: 10, Left: 12, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				head := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.pingIcon(gtx, p) }),
						kit.Hspace(8),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Max.X = max(gtx.Constraints.Max.X-gtx.Dp(72), 0)
							return title.Layout(gtx)
						}),
						kit.Hspace(6),
						layout.Flexed(1, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, beside).Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.TextButton(gtx, &b.Close, "ping-close:"+id, "×")
						}),
					)
				})
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, append([]layout.FlexChild{head}, lines...)...)
			})
		})
	}))
}

func (u *UI) pingWhat(gtx layout.Context, p core.Ping, colour color.NRGBA) layout.Dimensions {
	what := u.Label(theme.FontUI, theme.TextSizeNote, colour, p.What)
	if p.Detail == "" {
		return what.Layout(gtx)
	}
	what.MaxLines = 1
	text := p.Detail
	if !strings.HasSuffix(p.What, ":") {
		text = "· " + text
	}
	detail := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text)
	detail.MaxLines = 1
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(what.Layout),
		kit.Hspace(4),
		layout.Flexed(1, detail.Layout),
	)
}

func (u *UI) muteNoticeLines(p core.Ping, b *shipview.PingButtons) []layout.FlexChild {
	id := string(p.ID)
	inset := layout.Inset{Left: 22, Right: 8, Top: 2}
	detail := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, p.Detail)
	detail.MaxLines = 3
	lines := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return inset.Layout(gtx, u.Label(theme.FontUIBold, theme.TextSizeNote, theme.TextDim, p.What).Layout)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return inset.Layout(gtx, detail.Layout) }),
	}
	if p.ID != core.StillMutedPingID {
		return lines
	}
	link := func(c *widget.Clickable, label, text string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.LinkSized(gtx, c, label+":"+id, text, theme.TextSizeNote)
		})
	}
	return append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 22, Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, link(&b.Unmute, "ping-unmute", "Unmute"), kit.Hspace(14), link(&b.Show, "ping-show", "Show what came"))
		})
	}))
}

func (u *UI) pingIcon(gtx layout.Context, p core.Ping) layout.Dimensions {
	switch {
	case p.Kind == core.PingPR:
		return u.NewsIcon(gtx, p.News, 14)
	case p.ID == core.StillMutedPingID:
		return kit.SmallIconColour(gtx, u.icons.BellPaused, 14, theme.TextDim)
	case p.Kind == core.PingMute:
		return kit.SmallIconColour(gtx, u.icons.Bell, 14, theme.TextDim)
	case p.Concierge:
		return kit.HatIcon(gtx, gtx.Dp(14), theme.Accent)
	case p.Kind == core.PingUsage:
		return uiview.FilledDot(gtx, theme.Batch, gtx.Dp(theme.Dot))
	case p.Kind == core.PingTest:
		return uiview.FilledDot(gtx, theme.StatusColor(core.Done), gtx.Dp(theme.Dot))
	}
	return uiview.FilledDot(gtx, theme.StatusPulse(p.Status(), u.PingPulse(gtx, p)), gtx.Dp(theme.Dot))
}

func (u *UI) pingMoreRow(gtx layout.Context, n int) layout.Dimensions {
	return u.pingMore.Layout(gtx, kit.Labelled("pings:more", func(gtx layout.Context) layout.Dimensions {
		h := gtx.Dp(26)
		sz := image.Pt(gtx.Constraints.Min.X, h)
		r := gtx.Dp(8)
		held, over := u.Held(&u.pingMore, "pings:more"), u.pingMore.Hovered()
		kit.FillRoundRect(gtx, sz, kit.StateFill(theme.Surface, theme.Hover, theme.Pressed, held, over), r)
		u.Strokes.Rrect(gtx, image.Rectangle{Max: sz}, r, 1, theme.BorderLight)
		ink := theme.TextDim
		if held || over {
			ink = theme.Text
		}
		cgtx := gtx
		cgtx.Constraints = layout.Exact(sz)
		layout.Center.Layout(cgtx, u.Label(theme.FontUI, theme.TextSizeSmall, ink, fmt.Sprintf("+%d more in Notifications", n)).Layout)
		return layout.Dimensions{Size: sz}
	}))
}
