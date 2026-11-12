package ui

import (
	"fmt"
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) Recover() {
	u.dialog, u.stacked = &dialogState{}, nil
	u.popup = popupState{}
	u.menus = u.menus[:0]
	u.rename = renameState{}
	u.refocus = true
}

type brokenScreen struct {
	card                     crashCard
	restart, confirm, cancel widget.Clickable
	asking                   bool
	shown                    bool
}

const brokenAgentsShown = 8

func (u *UI) LayoutBroken(gtx layout.Context, rep crash.Report) layout.Dimensions {
	b := &u.broken
	b.card.failed(rep, b.shown)
	if !b.shown {
		b.asking = false
	}
	b.shown = true
	c := &b.card
	if c.try.Clicked(gtx) {
		gtx.Execute(op.InvalidateCmd{})
	}
	if c.copy.Clicked(gtx) {
		u.lastCopy = u.reportText(rep)
		copyText(gtx, u.lastCopy)
	}
	if c.show.Clicked(gtx) && u.crash.ShowLog != nil {
		u.crash.ShowLog()
	}
	if c.details.Clicked(gtx) {
		c.open = !c.open
	}
	if b.restart.Clicked(gtx) {
		b.asking = true
	}
	if b.cancel.Clicked(gtx) {
		b.asking = false
	}
	if b.confirm.Clicked(gtx) && b.asking && u.crash.Restart != nil {
		b.asking = false
		u.crash.Restart()
	}
	paint.Fill(gtx.Ops, theme.Bg)
	size := gtx.Constraints.Max
	width := min(gtx.Dp(640), size.X-gtx.Dp(48))
	working := 0
	for _, ag := range u.state.Agents {
		if ag.Status == core.Working {
			working++
		}
	}
	body := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.crashTitle(gtx, "bento couldn't draw its window", theme.TextSizeDisplay)
			}),
			vspace(8),
			layout.Rigid(u.wrapped(theme.TextDim, "bento itself is running, and so are your agents. Only the window is affected.")),
			vspace(16),
			layout.Rigid(u.brokenAgents),
			vspace(16),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.crashFacts(gtx, rep.Origin, "", c.when())
			}),
			vspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.crashDetails(gtx, "the window", c)
			}),
			vspace(16),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.brokenButtons(gtx, b)
			}),
			vspace(8),
			layout.Rigid(u.wrapped(theme.TextDim, restartCost(working))),
		)
	}
	return labelledBox("broken:the window", func(gtx layout.Context) layout.Dimensions {
		layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, size.Y)}
			return body(gtx)
		})
		return layout.Dimensions{Size: size}
	})(gtx)
}

func restartCost(working int) string {
	switch working {
	case 0:
		return "No agent is working, so restarting interrupts nothing."
	case 1:
		return "Restarting interrupts the agent that is working. It comes back as Interrupted, with Resume."
	}
	return fmt.Sprintf("Restarting interrupts the %d agents that are working. They come back as Interrupted, with Resume.", working)
}

func (u *UI) brokenButtons(gtx layout.Context, b *brokenScreen) layout.Dimensions {
	c := &b.card
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.button(gtx, &c.try, "crash-try:the window", "Try Again", true)
		}),
		hspace(theme.Pad),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.button(gtx, &c.copy, "crash-copy:the window", "Copy Report", false)
		}),
	}
	if u.crash.ShowLog != nil {
		children = append(children, hspace(theme.Pad), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.button(gtx, &c.show, "crash-show:the window", "Show crash.log", false)
		}))
	}
	children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
	}))
	switch {
	case u.crash.Restart == nil:
	case b.asking:
		children = append(children,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.button(gtx, &b.cancel, "crash-restart-cancel", "Cancel", false)
			}),
			hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.dangerButton(gtx, &b.confirm, "crash-restart-now", "Restart Now")
			}),
		)
	default:
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.button(gtx, &b.restart, "crash-restart", "Restart bento…", false)
		}))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

func (u *UI) brokenAgents(gtx layout.Context) layout.Dimensions {
	agents := u.state.Agents
	if len(agents) == 0 {
		return u.label(theme.FontUI, theme.TextSize, theme.TextDim, "No agents are running.").Layout(gtx)
	}
	head := fmt.Sprintf("%d agents", len(agents))
	if len(agents) == 1 {
		head = "1 agent"
	}
	children := []layout.FlexChild{
		layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, head).Layout),
		vspace(4),
	}
	for i := range agents {
		if i == brokenAgentsShown {
			more := fmt.Sprintf("… and %d more", len(agents)-i)
			children = append(children, layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.TextDim, more).Layout))
			break
		}
		ag := agents[i]
		children = append(children, layout.Rigid(labelledBox("broken-agent:"+ag.Status.String(), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = gtx.Dp(theme.RowHeight)
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.dotSized(gtx, ag.Status, false, theme.Dot)
				}),
				hspace(theme.Pad),
				layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.Text, u.brokenAgentName(ag)).Layout),
				hspace(theme.Pad),
				layout.Flexed(1, u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, u.brokenAgentPlace(ag)).Layout),
				hspace(theme.Pad),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, agentState(ag.Status)).Layout),
			)
		})))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) brokenAgentName(ag core.Agent) string {
	if tab, ok := u.tabOf(&ag); ok && tab.Title != "" && !isNumber(tab.Title) {
		return tab.Title
	}
	return ag.Name
}

func (u *UI) brokenAgentPlace(ag core.Agent) string {
	sp, _ := u.state.Space(ag.SpaceID)
	if wt, ok := u.worktreeByID(ag.WorktreeID); ok {
		return sp.Name + " · " + agentBranch(wt)
	}
	return sp.Name
}

func agentState(s core.Status) string {
	if s == core.Blocked {
		return "needs you"
	}
	return s.String()
}

func (u *UI) LayoutBrokenPlain(gtx layout.Context, logPath string) layout.Dimensions {
	paint.Fill(gtx.Ops, theme.Surface)
	l := material.Body1(u.th.Theme, "bento couldn't draw its window, and kept running: your agents are still there. The details are in "+logPath+". Restarting bento (⌘Q, then open it again) usually brings the window back.")
	l.Color = theme.Text
	return layout.UniformInset(unit.Dp(24)).Layout(gtx, l.Layout)
}
