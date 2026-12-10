package windowview

import (
	"image"
	"image/color"
	"strconv"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const badgeCommandsShown = 6

func (u *WindowView) agentBadges(gtx layout.Context, st *RowState, ag core.Agent, shown core.Status) layout.Dimensions {
	subs := subagentsShown(ag, shown)
	_, hot := u.TerminalHeat(string(ag.PaneID))
	if !subs && ag.Shells == 0 && !hot {
		return layout.Dimensions{}
	}
	return layout.Inset{Left: agentSignGap, Right: agentSignGap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				dims, _ := u.AgentCPUMark(gtx, &st.cpuMark, st.agentIDsOf(ag.ID).cpu, ag)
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
					w := kit.BadgeStrokeWidth(px)
					u.Strokes.Glyph(gtx, kit.StrokeRobot, px, w, c)
					u.Strokes.Glyph(gtx, kit.FillRobotDots, px, w, c)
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
					u.Strokes.Glyph(gtx, kit.StrokePrompt, px, kit.BadgeStrokeWidth(px), c)
				})
			}),
		)
	})
}

func subagentsShown(ag core.Agent, shown core.Status) bool { return core.SubagentsShown(ag, shown) }

func (u *WindowView) agentBadgesTip(gtx layout.Context, st *RowState, ag core.Agent, shown core.Status, row image.Point) {
	cpu := st.cpuMark.Tip.Showing(gtx.Now)
	subs := !cpu && subagentsShown(ag, shown) && st.subsTip.Showing(gtx.Now)
	shells := !cpu && !subs && ag.Shells > 0 && st.shellsTip.Showing(gtx.Now)
	if !cpu && !subs && !shells || u.Modal() != "" {
		return
	}
	id := string(ag.ID)
	switch {
	case cpu:
		shownAg := ag
		u.AgentCPUTip(gtx, &st.cpuMark, &shownAg, row)
	case subs:
		u.TooltipBox(gtx, "tooltip:agent-subagents:"+id, row, kit.TipRight, 380, func(gtx layout.Context) layout.Dimensions {
			if at := core.SubagentLinesChangeAt(ag.SubagentList, gtx.Now); !at.IsZero() {
				gtx.Execute(op.InvalidateCmd{At: at})
			}
			return u.BadgeTip(gtx, kit.Plural(ag.Subagents, "subagent", "subagents")+" running", subagentTipLines(ag.SubagentList, gtx.Now), false)
		})
	case shells:
		u.TooltipBox(gtx, "tooltip:agent-shells:"+id, row, kit.TipRight, 380, func(gtx layout.Context) layout.Dimensions {
			return u.BadgeTip(gtx, kit.Plural(ag.Shells, "background shell", "background shells")+" still running", shellLines(ag.ShellCommands), true)
		})
	}
}

func (u *WindowView) agentBadge(gtx layout.Context, tip *kit.Tooltip, id string, n int, draw func(layout.Context, int, color.NRGBA)) layout.Dimensions {
	ink := theme.TextDim
	return u.HoverArea(gtx, tip, u.Area(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				px := gtx.Dp(kit.BadgeGlyph)
				draw(gtx, px, ink)
				return layout.Dimensions{Size: image.Pt(px, px)}
			}),
			layout.Rigid(layout.Spacer{Width: 3}.Layout),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, ink, strconv.Itoa(n)).Layout),
		)
	}))
}

func (u *WindowView) BadgeTip(gtx layout.Context, head string, lines []string, mono bool) layout.Dimensions {
	children := []layout.FlexChild{layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.Text, head).Layout)}
	face := theme.FontUI
	if mono {
		face = theme.FontMono
	}
	for _, line := range lines {
		l := u.Label(face, theme.TextSizeSmall, theme.TextDim, line)
		l.MaxLines = 1
		children = append(children, layout.Rigid(layout.Spacer{Height: unit.Dp(2)}.Layout), layout.Rigid(l.Layout))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func subagentTipLines(subs []core.Subagent, now time.Time) []string {
	lines := core.SubagentLines(subs, now)
	if len(lines) > badgeCommandsShown {
		lines = append(lines[:badgeCommandsShown], "and "+strconv.Itoa(len(subs)-badgeCommandsShown)+" more")
	}
	return append(lines, "The agent stays Working until the last one ends.")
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
