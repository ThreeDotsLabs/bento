package ui

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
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

func (u *UI) pingsTop(gtx layout.Context) int {
	if u.PingsUnder == 0 {
		return u.PingsTop
	}
	return max(u.PingsTop, u.PingsUnder+gtx.Dp(pingGap)-gtx.Dp(pingEdge))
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
	if u.holdPings(gtx, shown) || len(shown) == 0 {
		return
	}
	u.pingStack(gtx, top, shown, true)
}

func (u *UI) pingStack(gtx layout.Context, top int, shown []core.Ping, live bool) {
	total := len(shown)
	folded := 0
	if len(shown) > pingsShown {
		if at := slices.IndexFunc(shown, func(p core.Ping) bool { return u.balloonHeld(pingStopID(p.ID)) }); live && at >= pingsShown {
			shown = append(slices.Clone(shown[:pingsShown-1]), shown[at])
			folded = total - pingsShown
		} else {
			shown, folded = shown[:pingsShown], len(shown)-pingsShown
		}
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
	room := size.X - gtx.Dp(pingEdge) - gtx.Dp(windowview.CornerEdge)
	w := min(gtx.Dp(pingWidth), room)
	if w <= 0 {
		return
	}
	x := size.X - w - gtx.Dp(windowview.CornerEdge)
	y := top + gtx.Dp(pingEdge)
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, size.Y)}
	start := y
	var head op.CallOp
	headSize := image.Point{}
	if total >= 2 {
		if live {
			u.BalloonStopBegin(gtx, "pings:head", balloonRankPingHead, time.Time{})
		}
		m := op.Record(gtx.Ops)
		dims := u.pingHead(cgtx, total, live)
		head = m.Stop()
		headSize = dims.Size
		if live {
			u.balloonKeys.headStop, u.balloonKeys.headLook = u.balloonKeys.cur, u.balloonKeys.look
			u.balloonKeys.cur = balloonStop{}
		}
		y += dims.Size.Y + gtx.Dp(pingGap)
	}
	drawn := 0
	for i, p := range shown {
		alpha := u.pingAlpha(gtx, p)
		if alpha <= 0 {
			continue
		}
		w := min(gtx.Dp(u.pingWidthOf(p)), room)
		x := size.X - w - gtx.Dp(windowview.CornerEdge)
		cgtx := gtx
		cgtx.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, size.Y)}
		if live {
			u.BalloonStopBegin(gtx, pingStopID(p.ID), balloonRankPing+i, p.At)
		}
		m := op.Record(gtx.Ops)
		fade := paint.PushOpacity(gtx.Ops, alpha)
		dims := u.pingNotice(cgtx, p)
		fade.Pop()
		call := m.Stop()
		if u.PingsBottom > 0 && y+dims.Size.Y > u.PingsBottom-gtx.Dp(pingGap) {
			folded += len(shown) - i
			u.balloonKeys.cur = balloonStop{}
			break
		}
		st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		if live {
			u.BalloonStopEnd(gtx, dims.Size)
		}
		st.Pop()
		y += dims.Size.Y + gtx.Dp(pingGap)
		drawn++
		if !live {
			continue
		}
		u.pingsDrawn = append(u.pingsDrawn, p.ID)
		b := u.pingButtons(p.ID)
		if hovered := b.Open.Hovered() || u.balloonHeld(pingStopID(p.ID)); hovered != b.Hovered && (!p.Until.IsZero() || p.Held) {
			b.Hovered = hovered
			u.sink.Push(core.HoverPing{ID: p.ID, Hover: hovered, At: gtx.Now})
		}
	}
	switch {
	case total >= 2 && drawn > 0:
		st := op.Offset(image.Pt(x, start)).Push(gtx.Ops)
		head.Add(gtx.Ops)
		if live {
			u.balloonKeys.cur, u.balloonKeys.look = u.balloonKeys.headStop, u.balloonKeys.headLook
			u.BalloonStopEnd(gtx, headSize)
		}
		st.Pop()
	case total >= 2:
		y = start
	}
	if folded == 0 {
		return
	}
	m := op.Record(gtx.Ops)
	dims := u.pingMoreRow(cgtx, folded)
	more := m.Stop()
	if u.PingsBottom > 0 && y+dims.Size.Y > u.PingsBottom-gtx.Dp(pingGap) {
		return
	}
	st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	more.Add(gtx.Ops)
	if live {
		u.BalloonStopBegin(gtx, "pings:more", balloonRankPingMore, time.Time{})
		u.balloonWhole("more", "Open Notifications", u.pingMore.Click)
		u.BalloonStopEnd(gtx, dims.Size)
	}
	st.Pop()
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
	case p.Kind == core.PingSlept:
		u.openAwakeSettings()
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
	b := u.pingButtons(p.ID)
	u.balloonWhole("open", "Open", b.Open.Click)
	u.balloonKeys.cur.dismiss = b.Close.Click
	b.Keyed = u.BalloonLink
	if p.Kind == core.PingShell && p.Shell != nil {
		return u.shellNotice(gtx, p)
	}
	id := string(p.ID)
	what := theme.TextDim
	if p.Kind == core.PingInput || p.Kind == core.PingApproval {
		what = theme.StatusColor(core.Blocked)
	}
	beside := ""
	lines := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 16, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.pingWhat(gtx, p, what)
		})
	})}
	if p.Where != "" {
		where := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, p.Where)
		where.MaxLines = 1
		lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 16, Right: 8, Top: 1}.Layout(gtx, where.Layout)
		}))
	}
	if p.Kind == core.PingPR {
		if !p.PR.IsZero() {
			beside = shipview.PrNumber(p.PR)
		}
		lines = u.PrNoticeLines(p)
		if send, ok := u.PrNoticeSend(p); ok {
			lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.PrNoticeActions(gtx, b, id, send) }))
		}
		if p.Foot {
			lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.PrNoticeFoot(gtx, b, id) }))
		}
	}
	if p.Kind == core.PingMute {
		lines = u.muteNoticeLines(p, b)
	}
	title := u.Label(theme.FontUIBold, theme.TextSize, theme.Text, p.Title)
	title.MaxLines = 1
	content := func(gtx layout.Context) layout.Dimensions {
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
	}
	return layout.Stack{}.Layout(gtx,
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			return b.Open.Layout(gtx, kit.Labelled("ping:"+id, func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: gtx.Constraints.Min}
			}))
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			return asksheet.ResultFrame(&u.Kit, gtx, content)
		}),
	)
}

func (u *UI) pingWhat(gtx layout.Context, p core.Ping, colour color.NRGBA) layout.Dimensions {
	what := u.Label(theme.FontUI, theme.TextSizeNote, colour, p.What)
	if p.Kind == core.PingSlept {
		what.MaxLines = 3
	}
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
			return inset.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, p.What).Layout)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return inset.Layout(gtx, detail.Layout) }),
	}
	if p.ID != core.StillMutedPingID {
		return lines
	}
	link := func(c *widget.Clickable, label, text string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return b.Link(gtx, c, strings.TrimPrefix(label, "ping-"), text, func(gtx layout.Context) layout.Dimensions {
				return u.LinkSized(gtx, c, label+":"+id, text, theme.TextSizeNote)
			})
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
	case p.Kind == core.PingSlept:
		return kit.SmallIconColour(gtx, outlineIcon("moon"), 14, theme.TextDim)
	case p.Kind == core.PingMute:
		return kit.SmallIconColour(gtx, u.icons.Bell, 14, theme.TextDim)
	case p.Concierge:
		return kit.ConciergeMark(gtx, gtx.Dp(14), theme.Accent)
	case p.Kind == core.PingUsage:
		return uiview.FilledDot(gtx, theme.Batch, gtx.Dp(theme.Dot))
	case p.Kind == core.PingTest:
		return uiview.FilledDot(gtx, theme.StatusColor(core.Done), gtx.Dp(theme.Dot))
	}
	return uiview.FilledDot(gtx, theme.StatusPulse(p.Status(), u.PingPulse(gtx, p)), gtx.Dp(theme.Dot))
}

func (u *UI) pingMoreRow(gtx layout.Context, n int) layout.Dimensions {
	return u.moreInNotifications(gtx, &u.pingMore, "pings:more", n)
}

func (u *UI) moreInNotifications(gtx layout.Context, c *widget.Clickable, id string, n int) layout.Dimensions {
	return c.Layout(gtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
		h := gtx.Dp(26)
		sz := image.Pt(gtx.Constraints.Min.X, h)
		held, over := u.Held(c, id), c.Hovered()
		kit.PlainFace(gtx, sz, over, held)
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

func pingStopID(id core.ID) string { return "ping:" + string(id) }
