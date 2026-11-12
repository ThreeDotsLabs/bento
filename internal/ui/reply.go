package ui

import (
	"image"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const shipReplyRow = "ship:reply"

type replyOpened map[core.ID]time.Time

func replyAsks(ag core.Agent) string {
	if ag.Verdict != core.VerdictAsks {
		return ""
	}
	return ag.LeftLine
}

func (u *UI) replyTerminal(gtx layout.Context, ag core.Agent, focus bool) layout.Dimensions {
	if r := ag.Reply(); r.Has() && !r.Read && u.replySeen[ag.PaneID] != r.At {
		if u.replySeen == nil {
			u.replySeen = replyOpened{}
		}
		u.replySeen[ag.PaneID] = r.At
		u.sink.Push(core.ReplyOpened{AgentID: ag.ID})
	}
	_, _, pane, ok := u.state.Pane(ag.PaneID)
	if !ok {
		fill(gtx, theme.Bg)
		return u.emptyHint(gtx, ag.Name+"'s tab is closed.")
	}
	tag := &u.term.state(pane.ID).tag
	if focus {
		u.term.refocus = pane.ID
	}
	if !gtx.Source.Focused(tag) {
		for {
			ev, ok := gtx.Event(key.Filter{Focus: &u.rootTag, Name: key.NameReturn})
			if !ok {
				break
			}
			if e, ok := ev.(key.Event); ok && e.State == key.Press {
				gtx.Execute(key.FocusCmd{Tag: tag})
			}
		}
	}
	u.term.measure(u, gtx)
	gtx.Constraints = layout.Exact(gtx.Constraints.Max)
	return u.area("reply-terminal:"+string(pane.ID), func(gtx layout.Context) layout.Dimensions {
		return u.term.layout(u, gtx, pane, u.shells(pane.ID))
	})(gtx)
}

func (u *UI) replyMark(gtx layout.Context, size unit.Dp) layout.Dimensions {
	px := gtx.Dp(size)
	fillEllipse(gtx, image.Rectangle{Max: image.Pt(px, px)}, theme.Accent)
	ic := gtx.Dp(size * 9 / 16)
	off := (px - ic) / 2
	st := op.Offset(image.Pt(off, off)).Push(gtx.Ops)
	smallIconColour(gtx, u.icons.comment, unit.Dp(float32(size)*9/16), theme.TextOnAccent)
	st.Pop()
	return layout.Dimensions{Size: image.Pt(px, px)}
}

func replyLine(said core.AgentReply) string {
	for line := range strings.Lines(said.Text) {
		line = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "#>*- "))
		for _, mark := range []string{"**", "__", "`"} {
			line = strings.ReplaceAll(line, mark, "")
		}
		if line != "" {
			return line
		}
	}
	return ""
}

func replyNewest(said core.AgentReply, card core.ApprovalCard) (string, time.Time) {
	if card.CallerSaid != "" && card.WaitingSince.After(said.At) {
		return card.CallerSaid, card.WaitingSince
	}
	return replyLine(said), said.At
}

func (v *overviewView) replyBody(u *UI, gtx layout.Context, s *ovShown, size image.Point) layout.Dimensions {
	gtx.Constraints = layout.Exact(size)
	if g, _ := v.arrival.guarding(s.it.PaneID, gtx.Now); g {
		gtx = gtx.Disabled()
	}
	return u.replyTerminal(gtx, *s.agent, false)
}

func (u *UI) replyTakesReturn() bool {
	if !u.overviewInside() {
		return false
	}
	v := &u.overview
	id := v.curID
	switch {
	case id == "":
		return false
	case v.frontView() == ovViewReply:
	case ovShipView(v.cur, v.frontView()) && v.frontView() == core.ShipViewChanges:
		sc := u.shipSteps[homeOverviewShip]
		if sc == nil || sc.card != v.cur.card.ID || sc.stepSel != shipReplyRow {
			return false
		}
	default:
		return false
	}
	u.term.refocus = id
	return true
}
