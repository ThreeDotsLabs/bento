package windowview

import (
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *WindowView) McpWaitOf(pane core.ID) uiview.McpWait {
	if u.PromptCount(pane) > 0 {
		return uiview.McpWaitPrompt
	}
	if _, ok := u.SignInOf(pane); ok {
		return uiview.McpWaitSignIn
	}
	if pane == core.CallerConcierge {
		return uiview.McpWaitNone
	}
	if _, _, p, ok := u.State().Pane(pane); ok {
		for _, x := range u.McpWaiting(p) {
			if u.McpAsked(pane, x.Name) {
				return uiview.McpWaitServer
			}
		}
	}
	return uiview.McpWaitNone
}

func (u *WindowView) mcpWaitView(pane core.ID) uiview.SlotView {
	ag, _ := u.State().AgentForPane(pane)
	p := core.Pane{ID: pane}
	if _, _, pp, ok := u.State().Pane(pane); ok {
		p = pp
	}
	if pane == core.CallerConcierge {
		ag.Name = "the Concierge"
	}
	switch u.McpWaitOf(pane) {
	case uiview.McpWaitSignIn:
		return u.SignInBar(p, ag, "ov:")
	case uiview.McpWaitServer:
		return u.McpNewBar(p, ag)
	}
	return uiview.SlotView{}
}

func (u *WindowView) mcpWords(pane core.ID) string {
	switch u.McpWaitOf(pane) {
	case uiview.McpWaitSignIn:
		w, _ := u.SignInOf(pane)
		return "to sign in: " + w.Server
	case uiview.McpWaitServer:
		_, _, p, _ := u.State().Pane(pane)
		if w := u.McpWaiting(p); len(w) > 0 {
			return "asks for " + w[0].Name
		}
	case uiview.McpWaitPrompt:
		if st, a, ok := u.PromptFront(pane, uiview.PromptOverview); ok {
			if group := u.ReadGroupOf(st, a); len(group) > 0 {
				return "to allow: " + kit.Plural(len(group), "read", "reads") + " on GitHub"
			}
			what := ""
			switch a.Ref.Kind {
			case core.AskHeld:
				it := a.Card.Items[0]
				what = core.MCPServerWords(it.Param(core.MCPParamServer)) + " · " + it.Param(core.MCPParamTool)
			case core.AskClaude:
				what = core.MCPServerWords(a.Ask.Server) + " · " + a.Ask.Tool
			default:
				what = uiview.ReadWords(a.Read)
			}
			return "to allow: " + what
		}
	}
	return ""
}

func (u *WindowView) McpPrimary(pane core.ID, home uiview.PromptHome) bool {
	switch u.McpWaitOf(pane) {
	case uiview.McpWaitSignIn:
		w, _ := u.SignInOf(pane)
		u.SignInFromBar(w)
		return true
	case uiview.McpWaitServer:
		_, _, p, _ := u.State().Pane(pane)
		if w := u.McpWaiting(p); len(w) > 0 {
			u.ReviewServer(pane, "")
			return true
		}
	case uiview.McpWaitPrompt:
		return u.PromptAllowOnce(pane, home)
	}
	return false
}

func (v *OverviewView) mcpBody(u *WindowView, gtx layout.Context, s *OvShown) layout.Dimensions {
	size := gtx.Constraints.Max
	kit.FillRect(gtx, size, theme.Bg)
	pane := s.It.PaneID
	if u.McpWaitOf(pane) == uiview.McpWaitPrompt {
		return v.promptBody(u, gtx, s)
	}
	bar := u.mcpWaitView(pane)
	if bar.Text == "" {
		return u.EmptyHint(gtx, "Nothing waits here now.")
	}
	strip := "ov:" + bar.Strip
	var more []uiview.StripAction
	if bar.Menu != nil {
		for _, m := range bar.Menu() {
			if !m.Disabled {
				more = append(more, uiview.StripAction{Id: "ov-menu:" + m.Id, Label: m.Label, Do: m.Action, Keeps: bar.Keeps})
			}
		}
	}
	for _, a := range append(slices.Clone(bar.Actions), more...) {
		if u.StripButton(strip, a.Id).Clicked(gtx) && a.Do != nil {
			a.Do()
			if !a.Keeps {
				v.Deck.decided(u, v, s.It.PaneID, strings.ToLower(a.Label))
			}
		}
	}
	noteInk := bar.NoteInk
	if noteInk == (kit.Colour{}) {
		noteInk = theme.TextDim
	}
	return layout.UniformInset(28).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUIMedium, theme.TextSizeDisplay, theme.Text, bar.Text)
				l.MaxLines = 3
				return u.Area("overview-mcp:title", l.Layout)(gtx)
			}),
		}
		if bar.Note != "" {
			children = append(children, kit.Vspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeNote, noteInk, bar.Note)
				l.MaxLines = 3
				return u.Area("overview-mcp:note", l.Layout)(gtx)
			}))
		}
		for _, a := range slices.Backward(bar.Actions) {
			if a.Tip != "" && (a.Primary || a.Chord != "" || bar.NoteInk != (kit.Colour{})) {
				children = append(children, kit.Vspace(theme.PadSmall), layout.Rigid(u.NoteColour(a.Tip, theme.TextDim)))
				break
			}
		}
		children = append(children, kit.Vspace(20), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(mcpButtonRow(u, strip, more)),
				layout.Rigid(mcpButtonRow(u, strip, bar.Actions)),
			)
		}), layout.Flexed(1, layout.Spacer{}.Layout), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.lastLines(u, gtx, s, gtx.Dp(132))
		}))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

const ovPromptLinesMin unit.Dp = 320

func (v *OverviewView) promptBody(u *WindowView, gtx layout.Context, s *OvShown) layout.Dimensions {
	pane := s.It.PaneID
	u.PromptSee(pane, uiview.PromptOverview)
	st := u.PromptStateOf(pane, uiview.PromptOverview)
	prompt := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = 0
		return u.Prompt(gtx, pane, uiview.PromptOverview)
	}
	dims := layout.UniformInset(28).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if gtx.Constraints.Max.X >= gtx.Dp(uiview.PromptMaxWidth+16+ovPromptLinesMin) {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(prompt),
				kit.Hspace(16),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return v.lastLines(u, gtx, s, gtx.Constraints.Max.Y)
				}),
			)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Flexed(1, prompt),
			kit.Vspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return v.lastLines(u, gtx, s, gtx.Dp(132))
			}),
		)
	})
	if st.Answered {
		st.Answered = false
		v.Deck.decided(u, v, s.It.PaneID, "answered it")
	}
	return dims
}

func mcpButtonRow(u *WindowView, strip string, actions []uiview.StripAction) layout.Widget {
	var row []layout.FlexChild
	for _, a := range actions {
		a := a
		label := a.Label
		if a.Chord != "" {
			label += "  " + a.Chord
		}
		btn := u.For(u.StripButton(strip, a.Id), a.Of)
		row = append(row, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.BusyButton(gtx, btn, "overview-mcp:"+a.Id, label, a.Primary, a.Busy)
			})
		}))
	}
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, row...)
	}
}
