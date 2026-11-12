package ui

import (
	"fmt"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func resumable(ag core.Agent) bool { return ag.Status == core.Interrupted && !ag.Resuming }

func (u *UI) resumeTip() string {
	return fmt.Sprintf("Types %q into the session", u.state.Settings.ResumePromptText())
}

func (u *UI) rowResume(gtx layout.Context, st *rowState, ag core.Agent) layout.Dimensions {
	id := string(ag.ID)
	dims := u.hoverArea(gtx, &st.resumeTip, func(gtx layout.Context) layout.Dimensions {
		return u.smallButton(gtx, &st.resume, "agent-resume:"+id, "Resume", false)
	})
	if st.resumeTip.showing(gtx.Now) && u.modal() == "" {
		u.tooltipBox(gtx, "tooltip:agent-resume:"+id, dims.Size, tipRight, 280, u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, ageTip(ag, gtx.Now)+". "+u.resumeTip()).Layout)
	}
	return dims
}

func (v *agentsView) interruptedLine(u *UI, gtx layout.Context) layout.Dimensions {
	total, left := 0, 0
	for _, ag := range u.state.Agents {
		if ag.Status == core.Interrupted {
			total++
			if !ag.Resuming {
				left++
			}
		}
	}
	if left > 0 && v.resumeAll.Clicked(gtx) {
		u.sink.Push(core.ResumeInterrupted{})
	}
	if left > 0 && v.markAllIdle.Clicked(gtx) {
		u.sink.Push(core.DismissInterrupted{})
	}
	count := u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.Text, plural(total, "agent", "agents")+" interrupted by the restart")
	count.MaxLines = 1
	dot := layout.Rigid(u.dotWidget(core.Interrupted, false))
	actions := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if left == 0 {
				return u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "resuming…").Layout(gtx)
			}
			dims := u.hoverArea(gtx, &v.resumeAllTip, func(gtx layout.Context) layout.Dimensions {
				return u.smallButton(gtx, &v.resumeAll, "agents:resume-all", "Resume All", true)
			})
			if v.resumeAllTip.showing(gtx.Now) && u.modal() == "" {
				u.tooltipBox(gtx, "tooltip:agents-resume-all", dims.Size, tipBelow, 280, u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, u.resumeTip()+" of each").Layout)
			}
			return dims
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if left == 0 {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.tipped(gtx, "tooltip:agents-mark-all-idle", "Leaves them at their prompt, their turn unfinished", func(gtx layout.Context) layout.Dimensions {
					return u.smallButton(gtx, &v.markAllIdle, "agents:mark-all-idle", "Mark All as Idle", false)
				})
			})
		}),
	}
	bar := func(children ...layout.FlexChild) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return hbar(gtx, theme.RowHeight+4, theme.SurfaceRaised, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
				})
			})
		}
	}
	return u.area("agents:interrupted", func(gtx layout.Context) layout.Dimensions {
		if gtx.Constraints.Max.X >= gtx.Dp(interruptedLineWide) {
			return bar(append([]layout.FlexChild{dot, hspace(theme.Pad), layout.Flexed(1, count.Layout)}, actions...)...)(gtx)
		}
		under := append([]layout.FlexChild{hspace(theme.Dot + theme.Pad)}, actions...)
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(bar(dot, hspace(theme.Pad), layout.Flexed(1, count.Layout))),
			layout.Rigid(bar(under...)),
		)
	})(gtx)
}

const interruptedLineWide unit.Dp = 360

func (u *UI) interruptedSays(ag core.Agent, now time.Time) (text string, actions []stripAction) {
	id := string(ag.ID)
	prompt := fmt.Sprintf("%q", u.state.Settings.ResumePromptText())
	if ag.Resuming {
		return "Resuming · " + prompt + " is typed as soon as " + core.AgentKindOfName(ag.Name).Display() + " is up", nil
	}
	text = "Interrupted by the restart " + clockTime(ag.LastEventAt, now) + " · its turn did not finish · Resume types " + prompt
	return text, []stripAction{
		{id: "btn:resume:" + id, label: "Resume", primary: true, do: func() { u.sink.Push(core.ResumeInterrupted{AgentID: ag.ID}) }},
		{id: "btn:mark-idle:" + id, label: "Mark as Idle", do: func() { u.sink.Push(core.DismissInterrupted{AgentID: ag.ID}) }},
	}
}

func (u *UI) interruptedBar(ag core.Agent, now time.Time) slotView {
	id := "interrupted:" + string(ag.ID)
	text, actions := u.interruptedSays(ag, now)
	return slotView{strip: id, accent: theme.StatusColor(core.Interrupted), textID: id, text: text, ink: theme.Text, actions: actions}
}
