package ui

import (
	"fmt"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type shipAsk struct {
	start, ask, send, cancel, prs widget.Clickable
	ed                            widget.Editor
	open, focus                   bool
}

func (u *UI) shipAskOf(wt core.ID) *shipAsk {
	if u.shipAsks == nil {
		u.shipAsks = map[core.ID]*shipAsk{}
	}
	a, ok := u.shipAsks[wt]
	if !ok {
		a = &shipAsk{}
		u.shipAsks[wt] = a
	}
	return a
}

func (u *UI) shipAgentOf(wt core.ID) (core.Agent, bool) {
	for _, ag := range u.state.Agents {
		if ag.WorktreeID == wt {
			return ag, true
		}
	}
	return core.Agent{}, false
}

func (u *UI) shipStart(wt core.Worktree) {
	u.sink.Push(core.ShipWorktree{WorktreeID: wt.ID})
}

func shipAskPrompt(wt core.Worktree) string {
	return "Ship your work in " + wt.Branch + " with bento's ship tool: commit what is ready, push it and open a pull request. I review the proposal in bento before anything leaves the Mac."
}

func (u *UI) askToShip(wt core.Worktree) {
	if _, ok := u.shipAgentOf(wt.ID); !ok {
		return
	}
	u.sink.Push(core.OpenShip{WorktreeID: wt.ID})
	a := u.shipAskOf(wt.ID)
	if !a.open {
		a.ed.SetText(shipAskPrompt(wt))
	}
	a.open, a.focus = true, true
}

func (u *UI) shipAskSend(wt core.Worktree) {
	a := u.shipAskOf(wt.ID)
	ag, ok := u.shipAgentOf(wt.ID)
	text := strings.TrimSpace(a.ed.Text())
	if !ok || text == "" {
		return
	}
	u.sink.Push(core.QueuePrompt{AgentID: ag.ID, Text: text, At: u.now})
	a.open = false
	a.ed.SetText("")
}

func (u *UI) shipAskPanel(gtx layout.Context, wt core.Worktree) layout.Dimensions {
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
	u.textField(&a.ed, areaPane)
	return u.boxPadded(gtx, theme.BorderLight, theme.Surface, theme.Pad, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.area("ship-ask:head", u.label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, "What "+ag.Name+" gets, when its turn allows").Layout)),
			vspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				border := theme.BorderLight
				if gtx.Source.Focused(&a.ed) {
					border = theme.Accent
				}
				gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(120))
				return u.boxPadded(gtx, border, theme.Bg, theme.PadSmall+2, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					gtx.Constraints.Min.Y = gtx.Dp(40)
					es := material.Editor(u.th.Theme, &a.ed, "")
					es.Font, es.TextSize, es.Color, es.SelectionColor = theme.FontUI, theme.TextSizeNote, theme.Text, theme.TextSelection
					return u.area("ship-ask:text", es.Layout)(gtx)
				})
			}),
			vspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, ag.Name+" picks the steps; its proposal comes here to review.")
						l.MaxLines = 2
						return l.Layout(gtx)
					}),
					hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.button(gtx, &a.cancel, "ship-ask:cancel", "Cancel", false)
					}),
					hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.chordButton(gtx, &a.send, "ship-ask:send", "Send to "+ag.Name, u.hint(keymap.ShipApprove), true)
					}),
				)
			}),
		)
	})
}

func (u *UI) shipNothing(gtx layout.Context, wt core.Worktree) layout.Dimensions {
	a := u.shipAskOf(wt.ID)
	ag, hasAg := u.shipAgentOf(wt.ID)
	drafting := u.state.ShipDrafting(wt.ID)
	if a.start.Clicked(gtx) && !drafting {
		u.shipStart(wt)
	}
	if a.ask.Clicked(gtx) && hasAg {
		u.askToShip(wt)
	}
	if a.prs.Clicked(gtx) {
		u.showToolWindow(twPulls)
	}
	facts := ""
	if u.changes != nil {
		if ch, ok := u.changes.Changes(wt.ID); ok {
			facts = plural(len(ch.Files), "changed file", "changed files")
		}
	}
	if f, ok := u.freshnessOf(wt.ID); ok && f.Ahead > 0 {
		facts = strings.TrimPrefix(facts+", "+plural(f.Ahead, "commit", "commits")+" not on "+f.Base, ", ")
	}
	centred := func(w layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, w)
		})
	}
	line := func(id, s string, ink colour) layout.FlexChild {
		return centred(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(560))
			l := u.label(theme.FontUI, theme.TextSizeNote, ink, s)
			l.MaxLines = 3
			l.Alignment = text.Middle
			return u.area(id, l.Layout)(gtx)
		})
	}
	children := []layout.FlexChild{
		centred(u.area("ship:nothing", u.label(theme.FontUIMedium, theme.TextSizeTitle, theme.Text, "Nothing waits to ship in "+wt.Branch).Layout)),
	}
	if facts != "" {
		children = append(children, vspace(theme.PadSmall), line("ship:nothing:facts", facts, theme.TextDim))
	}
	children = append(children, vspace(theme.Pad*2), centred(func(gtx layout.Context) layout.Dimensions {
		buttons := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if drafting {
				return u.busyButton(gtx, &a.start, "ship:start", "Ship…", true, true)
			}
			return u.actionTip(gtx, "ship:start", "", keymap.ShipStart, tipBelow, func(gtx layout.Context) layout.Dimensions {
				return u.button(gtx, &a.start, "ship:start", "Ship…", true)
			})
		})}
		if hasAg {
			buttons = append(buttons, hspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.button(gtx, &a.ask, "ship:ask", "Ask "+ag.Name+" to Ship…", false)
			}))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, buttons...)
	}))
	switch {
	case drafting:
		words := "Reading what is here: the draft and its files, where the branch goes, the pull request…"
		if sc, ok := u.state.ShipScanOf(wt.ID); ok {
			words = sc.Words()
		}
		children = append(children, vspace(theme.Pad), line("ship:drafting", words, theme.TextDim))
	case u.state.ShipDraftErr(wt.ID) != "":
		children = append(children, vspace(theme.Pad), line("ship:draft-err", upperFirst(u.state.ShipDraftErr(wt.ID)), theme.Danger))
	}
	if a.open {
		children = append(children, vspace(theme.Pad), centred(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(620))
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return u.shipAskPanel(gtx, wt)
		}))
	} else {
		words := "Ship… drafts the commit, the push and the pull request from what is here; nothing happens before you approve it."
		children = append(children, vspace(theme.Pad), line("ship:nothing:ship", words, theme.TextDim))
		if hasAg {
			children = append(children, line("ship:nothing:ask", "Ask "+ag.Name+" to Ship… shows what it types into "+ag.Name+"'s terminal first; "+ag.Name+" picks the steps.", theme.TextDim))
		}
	}
	if f, ok := u.freshnessOf(wt.ID); ok && f.PR != nil {
		pr := f.PR
		children = append(children, vspace(theme.Pad*2), centred(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.area("ship:last", u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, fmt.Sprintf("Last shipped from here: #%d, merged %s ·", pr.Number, ago(gtx.Now, pr.MergedAt))).Layout)),
				hspace(4),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.linkSized(gtx, &a.prs, "ship:last:pulls", "Pull Requests", theme.TextSizeNote)
				}),
			)
		}))
	}
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx, children...)
	})
}
