package ui

import (
	"image"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

type replyOpened map[core.ID]time.Time

func (u *UI) ReplyTerminal(gtx layout.Context, ag core.Agent, focus bool) layout.Dimensions {
	if r := ag.Reply(); r.Has() && !r.Read && u.replySeen[ag.PaneID] != r.At {
		if u.replySeen == nil {
			u.replySeen = replyOpened{}
		}
		u.replySeen[ag.PaneID] = r.At
		u.sink.Push(core.ReplyOpened{AgentID: ag.ID})
	}
	_, _, pane, ok := u.state.Pane(ag.PaneID)
	if !ok {
		kit.Fill(gtx, theme.Bg)
		return u.EmptyHint(gtx, ag.Name+"'s tab is closed.")
	}
	tag := &u.Term.State(pane.ID).Tag
	if focus {
		u.Term.Refocus = pane.ID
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
	u.Term.Measure(&u.WindowView, gtx)
	gtx.Constraints = layout.Exact(gtx.Constraints.Max)
	return u.Area("reply-terminal:"+string(pane.ID), func(gtx layout.Context) layout.Dimensions {
		return u.Term.Layout(&u.WindowView, gtx, pane, u.shells(pane.ID))
	})(gtx)
}

func (u *UI) ReplyMark(gtx layout.Context, size unit.Dp) layout.Dimensions {
	px := gtx.Dp(size)
	kit.FillEllipse(gtx, image.Rectangle{Max: image.Pt(px, px)}, theme.Accent)
	ic := gtx.Dp(size * 9 / 16)
	off := (px - ic) / 2
	st := op.Offset(image.Pt(off, off)).Push(gtx.Ops)
	kit.SmallIconColour(gtx, u.icons.Comment, unit.Dp(float32(size)*9/16), theme.TextOnAccent)
	st.Pop()
	return layout.Dimensions{Size: image.Pt(px, px)}
}

func (u *UI) ReplyTakesReturn() bool {
	if !u.ReplyWaitsForReturn() {
		return false
	}
	u.Term.Refocus = u.Overview.CurID
	return true
}

func (u *UI) ReplyWaitsForReturn() bool {
	if !u.OverviewInside() {
		return false
	}
	v := &u.Overview
	id := v.CurID
	switch {
	case id == "":
		return false
	case v.FrontView() == windowview.OvViewReply:
	case windowview.OvShipView(v.Cur, v.FrontView()) && v.FrontView() == core.ShipViewChanges:
		sc := u.ShipSteps[uiview.HomeOverviewShip]
		if sc == nil || sc.Card != v.Cur.Card.ID || sc.StepSel != shipview.ShipReplyRow {
			return false
		}
	default:
		return false
	}
	return true
}
