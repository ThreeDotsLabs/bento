package ui

import (
	"fmt"
	"time"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

func (u *UI) ResumeTip() string {
	return fmt.Sprintf("Types %q into the session", u.state.Settings.ResumePromptText())
}

func (u *UI) RowResume(gtx layout.Context, st *windowview.RowState, ag core.Agent) layout.Dimensions {
	id := string(ag.ID)
	dims := u.HoverArea(gtx, &st.ResumeTip, func(gtx layout.Context) layout.Dimensions {
		return u.SmallButton(gtx, &st.Resume, "agent-resume:"+id, "Resume", false)
	})
	if st.ResumeTip.Showing(gtx.Now) && u.Modal() == "" {
		u.TooltipBox(gtx, "tooltip:agent-resume:"+id, dims.Size, kit.TipRight, 280, u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, windowview.AgeTip(ag, gtx.Now)+". "+u.ResumeTip()).Layout)
	}
	return dims
}

func (u *UI) interruptedSays(ag core.Agent, now time.Time) (text string, actions []uiview.StripAction) {
	id := string(ag.ID)
	prompt := fmt.Sprintf("%q", u.state.Settings.ResumePromptText())
	text = "Interrupted" + ag.InterruptedBy() + " " + windowview.ClockTime(ag.LastEventAt, now) + " · " + ag.InterruptedWhy() + " · Resume types " + prompt
	return text, []uiview.StripAction{
		{Id: "btn:resume:" + id, Label: "Resume", Primary: true, Do: func() { u.sink.Push(core.ResumeInterrupted{AgentID: ag.ID}) }},
		{Id: "btn:mark-idle:" + id, Label: "Mark as Idle", Do: func() { u.sink.Push(core.DismissInterrupted{AgentID: ag.ID}) }},
	}
}

func (u *UI) InterruptedBar(ag core.Agent, now time.Time) uiview.SlotView {
	id := "interrupted:" + string(ag.ID)
	text, actions := u.interruptedSays(ag, now)
	if r, put := u.state.ReminderOf(core.RemindInterrupted, ag.ID); put {
		return uiview.SlotView{Strip: id, Accent: theme.StatusColor(core.Interrupted), TextID: id, Text: windowview.InterruptedTitle(ag), Ink: theme.Text,
			Note: core.RemindsWords(r.Due, now), NoteInk: uiview.SbAmber(), Actions: actions[:1]}
	}
	return uiview.SlotView{Strip: id, Accent: theme.StatusColor(core.Interrupted), TextID: id, Text: text, Ink: theme.Text, Actions: actions}
}
