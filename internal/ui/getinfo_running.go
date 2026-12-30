package ui

import (
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) infoWholeTitle(ag core.Agent) string {
	title := u.AgentTitle(&ag)
	if title == "" || title == kit.CmpOr(ag.Name, "agent") {
		return ""
	}
	return title
}

type infoRunning struct {
	id, head string
	lines    []string
	mono     bool
}

func (u *UI) infoRunningNow(gtx layout.Context, ag core.Agent) []infoRunning {
	var out []infoRunning
	if core.SubagentsShown(ag, u.state.AgentStatus(&ag)) {
		if at := core.SubagentLinesChangeAt(ag.SubagentList, gtx.Now); !at.IsZero() {
			u.WakeAt(at)
		}
		lines := append(core.SubagentLines(ag.SubagentList, gtx.Now), "The agent stays Working until the last one ends.")
		out = append(out, infoRunning{id: "info-subagents", head: kit.Plural(ag.Subagents, "subagent", "subagents") + " running", lines: lines})
	}
	if ag.Shells > 0 {
		out = append(out, infoRunning{id: "info-shells", head: kit.Plural(ag.Shells, "background shell", "background shells") + " still running", lines: core.ShellLines(ag.ShellCommands), mono: true})
	}
	return out
}

type infoMark struct {
	id  string
	box layout.Widget
}

func (u *UI) infoMarksNow(ag core.Agent) []infoMark {
	var out []infoMark
	if u.state.RowShare(&ag, u.now) > 0 {
		out = append(out, infoMark{"info-share", func(gtx layout.Context) layout.Dimensions { return u.AgentShareBox(gtx, ag) }})
	}
	if _, _, ok := u.state.AgentRemEnvOf(&ag); ok {
		out = append(out, infoMark{"info-remenv", func(gtx layout.Context) layout.Dimensions { return u.AgentRemEnvBox(gtx, ag) }})
	}
	if box := u.AgentCPUBox(ag); box != nil {
		out = append(out, infoMark{"info-cpu", box})
	}
	return out
}

func (u *UI) infoMarksBlock(gtx layout.Context, marks []infoMark) layout.Dimensions {
	var children []layout.FlexChild
	for i, m := range marks {
		if i > 0 {
			children = append(children, layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout))
		}
		children = append(children, layout.Rigid(u.Area(m.id, m.box)))
	}
	return layout.Inset{Left: infoIn, Right: infoIn, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *UI) infoRunningBlock(gtx layout.Context, running []infoRunning) layout.Dimensions {
	var children []layout.FlexChild
	for i, r := range running {
		if i > 0 {
			children = append(children, layout.Rigid(layout.Spacer{Height: unit.Dp(6)}.Layout))
		}
		children = append(children, layout.Rigid(u.Area(r.id, u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.Text, r.head).Layout)))
		face := theme.FontUI
		if r.mono {
			face = theme.FontMono
		}
		for _, line := range r.lines {
			f := face
			if line == core.ShellUnread {
				f = theme.FontUI
			}
			l := u.Label(f, theme.TextSizeSmall, theme.TextDim, line)
			l.MaxLines = 0
			children = append(children, layout.Rigid(layout.Spacer{Height: unit.Dp(2)}.Layout), layout.Rigid(l.Layout))
		}
	}
	return layout.Inset{Left: infoIn, Right: infoIn, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}
