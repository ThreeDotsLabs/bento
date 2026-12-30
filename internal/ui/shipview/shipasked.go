package shipview

import (
	"image"
	"time"

	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *ShipView) askedSince(wt core.ID, card core.ApprovalCard) bool {
	if _, live := u.State().ShipCardOf(wt); live {
		return false
	}
	ask, state, ok := u.State().ShipAskOf(wt)
	return ok && (ask.At.After(card.Created) || state.Open() && card.State == core.CardRejected)
}

func (u *ShipView) shipNoCard(gtx layout.Context, wt core.Worktree) layout.Dimensions {
	ask, state, asked := u.State().ShipAskOf(wt.ID)
	if !asked || u.State().ShipDrafting(wt.ID) {
		return u.shipNothing(gtx, wt)
	}
	return u.shipAsked(gtx, wt, ask, state)
}

func shipAskedWords(ask core.ShipAsk, state core.ShipAskState, ag core.Agent, place, says string, reads bool, now time.Time) (title, line, waits string) {
	who := ask.Name
	title = "Asked " + who + " to ship" + core.Placed(" ", place)
	switch state {
	case core.ShipAskWaits, core.ShipAskHeld:
		if ag.InTurn() && state == core.ShipAskWaits {
			return title, who + " gets it when its turn ends.", who + "'s turn has to end first"
		}
		switch {
		case reads:
			waits = "bento reads " + place
		case state == core.ShipAskWaits:
			waits = "The ask waits in " + who + "'s tab"
		}
		return title, says, waits
	case core.ShipAskNeedsYou:
		return title, core.AsksFirstWords(who), ""
	case core.ShipAskNoCard:
		title, line = who+" proposed no card"+core.Placed(" for ", place), "What it said is in its tab."
		switch {
		case ask.Lost:
			line = "It was started again and lost the ask."
		case ag.TurnStopped:
			line = "You stopped its turn."
		case ag.TurnEndFailed:
			line = "Its turn failed. Its tab says why."
		case !ask.EndedAt.IsZero():
			line = "Its turn ended " + uiview.Ago(now, ask.EndedAt) + ". " + line
		}
		return title, line, ""
	case core.ShipAskCut:
		return who + " was cut off before it proposed a card", "Its turn stopped halfway. Its tab offers to go on.", ""
	case core.ShipAskExited:
		return who + " ended before it proposed a card", "Its tab says how it ended.", ""
	case core.ShipAskClosed:
		return who + "'s tab was closed before its card came", "Ship… lists the steps here without it.", ""
	}
	return title, "Its card opens here when " + who + " proposes it.", who + " is working on its card"
}

const shipAskedSlot = 36

func (u *ShipView) shipAsked(gtx layout.Context, wt core.Worktree, ask core.ShipAsk, state core.ShipAskState) layout.Dimensions {
	a := u.shipAskOf(wt.ID)
	ag, here := u.State().Agent(ask.AgentID)
	if a.start.Clicked(gtx) {
		u.ShareClick(keymap.ShipStart)
		u.ShipStart(wt)
	}
	if a.goTo.Clicked(gtx) && here {
		u.GoToAgent(ag.ID)
	}
	next, hasNext := u.shipAgentOf(wt.ID)
	again := hasNext && !state.Open()
	if again && a.ask.Clicked(gtx) {
		u.AskToShip(wt, next.ID)
	}
	first := &a.goTo
	if !here {
		first = u.For(&a.start, keymap.ShipStart)
	}
	if u.FocusArea() == uiview.AreaPane && u.Modal() == "" {
		u.KeyboardComes(gtx, "ship:"+string(wt.ID), "asked:"+string(state), first)
	}
	title, line, waits := shipAskedWords(ask, state, ag, wt.WorkPlace(), u.AskSentence(ag), u.State().AskReads(&ag) != "", gtx.Now)
	centred := func(w layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions { return layout.Center.Layout(gtx, w) })
	}
	words := func(id, s string, ink kit.Colour) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(560))
			l := u.Label(theme.FontUI, theme.TextSizeNote, ink, s)
			l.MaxLines, l.Alignment = 3, text.Middle
			return u.Area(id, l.Layout)(gtx)
		}
	}
	head := u.Label(theme.FontUIMedium, theme.TextSizeTitle, theme.Text, title)
	head.Alignment = text.Middle
	children := []layout.FlexChild{
		centred(u.Area("ship:asked", head.Layout)),
		kit.Vspace(theme.PadSmall),
		centred(func(gtx layout.Context) layout.Dimensions {
			row := []layout.FlexChild{}
			if waits != "" {
				row = append(row, layout.Rigid(u.Loader(theme.Accent, uiview.LoaderRegular)), kit.Hspace(theme.PadSmall))
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, append(row, layout.Rigid(words("ship:asked:line", line, theme.TextDim)))...)
		}),
		kit.Vspace(theme.Pad * 2),
		centred(func(gtx layout.Context) layout.Dimensions {
			var row []layout.FlexChild
			button := func(c *widget.Clickable, id, label, hint string, primary bool) {
				if len(row) > 0 {
					row = append(row, kit.Hspace(theme.PadSmall))
				}
				row = append(row, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.ChordButton(gtx, c, id, label, hint, primary)
				}))
			}
			if here {
				button(&a.goTo, "ship:asked:open", "Open "+ask.Name, "", !state.Goes())
			}
			if again {
				if cant := u.cantAsk(wt.ID, next); cant != "" {
					row = append(row, kit.Hspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.DisabledButton(gtx, "ship:ask", u.ShipRequestOf(wt, next).Label, cant)
					}))
				} else {
					button(&a.ask, "ship:ask", u.ShipRequestOf(wt, next).Label, "", false)
				}
			}
			if by := u.DrawnByHand("tab", wt); by.Why == "" {
				button(u.For(&a.start, keymap.ShipStart), "ship:start", by.Label, u.Hint(keymap.ShipStart), !here)
			} else {
				if len(row) > 0 {
					row = append(row, kit.Hspace(theme.PadSmall))
				}
				row = append(row, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.DisabledButton(gtx, "ship:start", by.Label, by.Why)
				}))
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, row...)
		}),
		centred(func(gtx layout.Context) layout.Dimensions {
			size := image.Pt(min(gtx.Constraints.Max.X, gtx.Dp(360)), gtx.Dp(shipAskedSlot))
			if waits != "" {
				gtx.Constraints = layout.Exact(size)
				gtx.Constraints.Min.Y = 0
				u.LoadLine(gtx, "ship:asked:wait:"+string(wt.ID), kit.Load{What: waits, Since: ask.OutSince()})
			}
			return layout.Dimensions{Size: size}
		}),
	}
	if err := u.State().ShipDraftErr(wt.ID); err != "" {
		children = append(children, kit.Vspace(theme.Pad), centred(words("ship:draft-err", uiview.UpperFirst(err), theme.Danger)))
	}
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx, children...)
	})
}

func (u *ShipView) shipAskedToo(gtx layout.Context, c *ShipCtx) layout.Dimensions {
	ask, state, asked := u.State().ShipAskOf(c.Wt.ID)
	if !c.Card.Open() || !core.IsShipCaller(c.Card.Caller) || !asked || !state.Open() {
		return layout.Dimensions{}
	}
	if c.St.toAsked.Clicked(gtx) {
		u.GoToAgent(ask.AgentID)
	}
	return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.shipAmber(gtx, "ship:asked-too", "You asked "+ask.Name+" to ship this too. It can't propose its card while yours is open.",
			&c.St.toAsked, "ship:asked-too:open", "Open "+ask.Name)
	})
}
