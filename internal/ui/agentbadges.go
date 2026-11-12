package ui

import (
	"image"
	"image/color"
	"strconv"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const badgeGlyph unit.Dp = 9

const badgeStroke = 1.6

const badgeCommandsShown = 6

func (u *UI) agentBadges(gtx layout.Context, st *rowState, ag core.Agent, shown core.Status) layout.Dimensions {
	subs := subagentsShown(ag, shown)
	_, hot := u.heatOf(perf.HeatTerminal(string(ag.PaneID)))
	if !subs && ag.Shells == 0 && !hot {
		return layout.Dimensions{}
	}
	return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				dims, _ := u.agentCPUMark(gtx, st, ag)
				return dims
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !hot || !subs && ag.Shells == 0 {
					return layout.Dimensions{}
				}
				return layout.Spacer{Width: theme.Pad}.Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !subs {
					return layout.Dimensions{}
				}
				return u.agentBadge(gtx, &st.subsTip, st.agentIDsOf(ag.ID).subs, ag.Subagents, func(gtx layout.Context, px int, c color.NRGBA) {
					w := badgeStrokeWidth(px)
					u.strokes.glyph(gtx, strokeRobot, px, w, c)
					u.strokes.glyph(gtx, fillRobotDots, px, w, c)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !subs || ag.Shells == 0 {
					return layout.Dimensions{}
				}
				return layout.Spacer{Width: theme.Pad}.Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if ag.Shells == 0 {
					return layout.Dimensions{}
				}
				return u.agentBadge(gtx, &st.shellsTip, st.agentIDsOf(ag.ID).shells, ag.Shells, func(gtx layout.Context, px int, c color.NRGBA) {
					u.strokes.glyph(gtx, strokePrompt, px, badgeStrokeWidth(px), c)
				})
			}),
		)
	})
}

func subagentsShown(ag core.Agent, shown core.Status) bool {
	return ag.Subagents > 0 && (shown == core.Working || shown == core.Blocked)
}

func (u *UI) agentBadgesTip(gtx layout.Context, st *rowState, ag core.Agent, shown core.Status, row image.Point) {
	if u.modal() != "" {
		return
	}
	id := string(ag.ID)
	switch {
	case st.cpuTip.showing(gtx.Now):
		u.agentCPUTip(gtx, st, &ag, row)
	case subagentsShown(ag, shown) && st.subsTip.showing(gtx.Now):
		u.tooltipBox(gtx, "tooltip:agent-subagents:"+id, row, tipRight, 380, func(gtx layout.Context) layout.Dimensions {
			return u.badgeTip(gtx, plural(ag.Subagents, "subagent", "subagents")+" running", []string{"The agent stays Working until the last one ends."}, false)
		})
	case ag.Shells > 0 && st.shellsTip.showing(gtx.Now):
		u.tooltipBox(gtx, "tooltip:agent-shells:"+id, row, tipRight, 380, func(gtx layout.Context) layout.Dimensions {
			return u.badgeTip(gtx, plural(ag.Shells, "background shell", "background shells")+" still running", shellLines(ag.ShellCommands), true)
		})
	}
}

func (u *UI) agentBadge(gtx layout.Context, tip *tooltip, id string, n int, draw func(layout.Context, int, color.NRGBA)) layout.Dimensions {
	ink := theme.TextDim
	return u.hoverArea(gtx, tip, u.area(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				px := gtx.Dp(badgeGlyph)
				draw(gtx, px, ink)
				return layout.Dimensions{Size: image.Pt(px, px)}
			}),
			layout.Rigid(layout.Spacer{Width: 3}.Layout),
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, ink, strconv.Itoa(n)).Layout),
		)
	}))
}

func badgeStrokeWidth(px int) float32 { return float32(px) * badgeStroke / 12 }

func (u *UI) badgeTip(gtx layout.Context, head string, lines []string, mono bool) layout.Dimensions {
	children := []layout.FlexChild{layout.Rigid(u.label(theme.FontUIBold, theme.TextSizeSmall, theme.Text, head).Layout)}
	face := theme.FontUI
	if mono {
		face = theme.FontMono
	}
	for _, line := range lines {
		l := u.label(face, theme.TextSizeSmall, theme.TextDim, line)
		l.MaxLines = 1
		children = append(children, layout.Rigid(layout.Spacer{Height: unit.Dp(2)}.Layout), layout.Rigid(l.Layout))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func shellLines(cmds []string) []string {
	var lines []string
	for i, c := range cmds {
		if i == badgeCommandsShown {
			lines = append(lines, "and "+strconv.Itoa(len(cmds)-i)+" more")
			break
		}
		if c == "" {
			c = "(a command bento could not read)"
		}
		lines = append(lines, c)
	}
	return lines
}
