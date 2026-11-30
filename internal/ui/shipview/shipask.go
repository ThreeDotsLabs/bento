package shipview

import (
	"fmt"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type ShipAsk struct {
	start, ask, send, cancel, prs widget.Clickable
	ed                            widget.Editor
	open, focus                   bool
}

func (u *ShipView) shipAskOf(wt core.ID) *ShipAsk {
	if u.ShipAsks == nil {
		u.ShipAsks = map[core.ID]*ShipAsk{}
	}
	a, ok := u.ShipAsks[wt]
	if !ok {
		a = &ShipAsk{}
		u.ShipAsks[wt] = a
	}
	return a
}

func (u *ShipView) shipAgentOf(wt core.ID) (core.Agent, bool) {
	for _, ag := range u.State().Agents {
		if ag.WorktreeID == wt {
			return ag, true
		}
	}
	return core.Agent{}, false
}

func (u *ShipView) ShipStart(wt core.Worktree) {
	u.Sink().Push(core.ShipWorktree{WorktreeID: wt.ID})
}

func shipAskPrompt(wt core.Worktree) string {
	return "Propose your work in " + wt.Branch + " on your card: commit what is ready, push it and open a pull request (commit, push and open_pr, then request_approval). I review the card in bento before anything leaves the Mac."
}

func (u *ShipView) AskToShip(wt core.Worktree) {
	if _, ok := u.shipAgentOf(wt.ID); !ok {
		return
	}
	u.Sink().Push(core.OpenShip{WorktreeID: wt.ID})
	a := u.shipAskOf(wt.ID)
	if !a.open {
		a.ed.SetText(shipAskPrompt(wt))
	}
	a.open, a.focus = true, true
}

func (u *ShipView) shipAskSend(wt core.Worktree) {
	a := u.shipAskOf(wt.ID)
	ag, ok := u.shipAgentOf(wt.ID)
	text := strings.TrimSpace(a.ed.Text())
	if !ok || text == "" {
		return
	}
	u.CountUse(func(c *reportpb.Usage) { c.Shipping.Ship.AgentAsked++ })
	u.Sink().Push(core.QueuePrompt{AgentID: ag.ID, Text: text, At: u.Now()})
	a.open = false
	a.ed.SetText("")
}

func (u *ShipView) shipAskPanel(gtx layout.Context, wt core.Worktree) layout.Dimensions {
	a := u.shipAskOf(wt.ID)
	ag, _ := u.shipAgentOf(wt.ID)
	if a.cancel.Clicked(gtx) {
		a.open = false
	}
	if a.send.Clicked(gtx) {
		u.shipAskSend(wt)
	}
	if a.focus {
		a.focus = false
		gtx.Execute(key.FocusCmd{Tag: &a.ed})
	}
	u.TextField(&a.ed, uiview.AreaPane)
	return u.BoxPadded(gtx, theme.BorderLight, theme.Surface, theme.Pad, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.Area("ship-ask:head", u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, "What "+ag.Name+" gets, when its turn allows").Layout)),
			kit.Vspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				border := theme.BorderLight
				if gtx.Source.Focused(&a.ed) {
					border = theme.Accent
				}
				gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(120))
				return u.BoxPadded(gtx, border, theme.Bg, theme.PadSmall+2, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					gtx.Constraints.Min.Y = gtx.Dp(40)
					es := material.Editor(u.Th.Theme, &a.ed, "")
					es.Font, es.TextSize, es.Color, es.SelectionColor = theme.FontUI, theme.TextSizeNote, theme.Text, theme.TextSelection
					return u.Area("ship-ask:text", es.Layout)(gtx)
				})
			}),
			kit.Vspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, ag.Name+" picks the steps; its proposal comes here to review.")
						l.MaxLines = 2
						return l.Layout(gtx)
					}),
					kit.Hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Button(gtx, &a.cancel, "ship-ask:cancel", "Cancel", false)
					}),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.ChordButton(gtx, &a.send, "ship-ask:send", "Send to "+ag.Name, u.Hint(keymap.ShipApprove), true)
					}),
				)
			}),
		)
	})
}

func (u *ShipView) shipNothing(gtx layout.Context, wt core.Worktree) layout.Dimensions {
	a := u.shipAskOf(wt.ID)
	ag, hasAg := u.shipAgentOf(wt.ID)
	drafting := u.State().ShipDrafting(wt.ID)
	if a.start.Clicked(gtx) && !drafting {
		u.CountAction(keymap.ShipStart, analytics.Click)
		u.ShipStart(wt)
	}
	if a.ask.Clicked(gtx) && hasAg {
		u.AskToShip(wt)
	}
	if a.prs.Clicked(gtx) {
		u.ShowToolWindow(uiview.TwPulls)
	}
	facts := ""
	if u.Changes() != nil {
		if ch, ok := u.Changes().Changes(wt.ID); ok {
			facts = kit.Plural(len(ch.Files), "changed file", "changed files")
		}
	}
	if f, ok := u.FreshnessOf(wt.ID); ok && f.Ahead > 0 {
		facts = strings.TrimPrefix(facts+", "+kit.Plural(f.Ahead, "commit", "commits")+" not on "+f.Base, ", ")
	}
	centred := func(w layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, w)
		})
	}
	line := func(id, s string, ink kit.Colour) layout.FlexChild {
		return centred(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(560))
			l := u.Label(theme.FontUI, theme.TextSizeNote, ink, s)
			l.MaxLines = 3
			l.Alignment = text.Middle
			return u.Area(id, l.Layout)(gtx)
		})
	}
	children := []layout.FlexChild{
		centred(u.Area("ship:nothing", u.Label(theme.FontUIMedium, theme.TextSizeTitle, theme.Text, "Nothing waits to ship in "+wt.Branch).Layout)),
	}
	if facts != "" {
		children = append(children, kit.Vspace(theme.PadSmall), line("ship:nothing:facts", facts, theme.TextDim))
	}
	children = append(children, kit.Vspace(theme.Pad*2), centred(func(gtx layout.Context) layout.Dimensions {
		buttons := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if drafting {
				return u.BusyButton(gtx, &a.start, "ship:start", "Ship…", true, true)
			}
			return u.ActionTip(gtx, "ship:start", "", keymap.ShipStart, kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, &a.start, "ship:start", "Ship…", true)
			})
		})}
		if hasAg {
			buttons = append(buttons, kit.Hspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, &a.ask, "ship:ask", "Ask "+ag.Name+" to Ship…", false)
			}))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, buttons...)
	}))
	switch {
	case drafting:
		words := "Reading what is here: the draft and its files, where the branch goes, the pull request…"
		if sc, ok := u.State().ShipScanOf(wt.ID); ok {
			words = sc.Words()
		}
		children = append(children, kit.Vspace(theme.Pad), line("ship:drafting", words, theme.TextDim))
	case u.State().ShipDraftErr(wt.ID) != "":
		children = append(children, kit.Vspace(theme.Pad), line("ship:draft-err", uiview.UpperFirst(u.State().ShipDraftErr(wt.ID)), theme.Danger))
	}
	if a.open {
		children = append(children, kit.Vspace(theme.Pad), centred(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(620))
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return u.shipAskPanel(gtx, wt)
		}))
	} else {
		words := "Ship… drafts the commit, the push and the pull request from what is here; nothing happens before you approve it."
		children = append(children, kit.Vspace(theme.Pad), line("ship:nothing:ship", words, theme.TextDim))
		if hasAg {
			children = append(children, line("ship:nothing:ask", "Ask "+ag.Name+" to Ship… shows what it types into "+ag.Name+"'s terminal first; "+ag.Name+" picks the steps.", theme.TextDim))
		}
	}
	if f, ok := u.FreshnessOf(wt.ID); ok && f.PR != nil {
		pr := f.PR
		children = append(children, kit.Vspace(theme.Pad*2), centred(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.Area("ship:last", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, fmt.Sprintf("Last shipped from here: #%d, merged %s ·", pr.Number, uiview.Ago(gtx.Now, pr.MergedAt))).Layout)),
				kit.Hspace(4),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.LinkSized(gtx, &a.prs, "ship:last:pulls", "Pull Requests", theme.TextSizeNote)
				}),
			)
		}))
	}
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx, children...)
	})
}
