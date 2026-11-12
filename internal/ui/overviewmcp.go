package ui

import (
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type mcpWait uint8

const (
	mcpWaitNone mcpWait = iota
	mcpWaitSignIn
	mcpWaitServer
	mcpWaitPrompt
)

func (u *UI) mcpWaitOf(pane core.ID) mcpWait {
	if u.promptCount(pane) > 0 {
		return mcpWaitPrompt
	}
	if _, ok := u.signInOf(pane); ok {
		return mcpWaitSignIn
	}
	if pane == core.CallerConcierge {
		return mcpWaitNone
	}
	if _, _, p, ok := u.state.Pane(pane); ok {
		for _, x := range u.mcpWaiting(p) {
			if u.mcpAsked(pane, x.Name) {
				return mcpWaitServer
			}
		}
	}
	return mcpWaitNone
}

func (u *UI) mcpWaitView(pane core.ID) slotView {
	ag, _ := u.state.AgentForPane(pane)
	p := core.Pane{ID: pane}
	if _, _, pp, ok := u.state.Pane(pane); ok {
		p = pp
	}
	if pane == core.CallerConcierge {
		ag.Name = "the Concierge"
	}
	switch u.mcpWaitOf(pane) {
	case mcpWaitSignIn:
		return u.signInBar(p, ag, "ov:")
	case mcpWaitServer:
		return u.mcpNewBar(p, ag)
	case mcpWaitPrompt:
		return u.promptBar(p)
	}
	return slotView{}
}

func (u *UI) mcpWords(pane core.ID) string {
	switch u.mcpWaitOf(pane) {
	case mcpWaitSignIn:
		w, _ := u.signInOf(pane)
		return "to sign in: " + w.Server
	case mcpWaitServer:
		_, _, p, _ := u.state.Pane(pane)
		if w := u.mcpWaiting(p); len(w) > 0 {
			return "asks for " + w[0].Name
		}
	case mcpWaitPrompt:
		if st, a, ok := u.promptFront(pane, promptOverview); ok {
			if group := u.readGroupOf(st, a); len(group) > 0 {
				return "to allow: " + plural(len(group), "read", "reads") + " on GitHub"
			}
			what := ""
			switch a.ref.Kind {
			case core.AskHeld:
				it := a.card.Items[0]
				what = core.MCPServerWords(it.Param(core.MCPParamServer)) + " · " + it.Param(core.MCPParamTool)
			case core.AskClaude:
				what = core.MCPServerWords(a.ask.Server) + " · " + a.ask.Tool
			default:
				what = readWords(a.read)
			}
			return "to allow: " + what
		}
	}
	return ""
}

func (u *UI) mcpPrimary(pane core.ID, home promptHome) bool {
	switch u.mcpWaitOf(pane) {
	case mcpWaitSignIn:
		w, _ := u.signInOf(pane)
		u.signInFromBar(w)
		return true
	case mcpWaitServer:
		_, _, p, _ := u.state.Pane(pane)
		if w := u.mcpWaiting(p); len(w) > 0 {
			u.reviewServer(pane, "")
			return true
		}
	case mcpWaitPrompt:
		return u.promptAllowOnce(pane, home)
	}
	return false
}

func (v *overviewView) mcpBody(u *UI, gtx layout.Context, s *ovShown) layout.Dimensions {
	size := gtx.Constraints.Max
	fillRect(gtx, size, theme.Bg)
	pane := s.it.PaneID
	if u.mcpWaitOf(pane) == mcpWaitPrompt {
		return v.promptBody(u, gtx, s)
	}
	bar := u.mcpWaitView(pane)
	if bar.text == "" {
		return u.emptyHint(gtx, "Nothing waits here now.")
	}
	strip := "ov:" + bar.strip
	var more []stripAction
	if bar.menu != nil {
		for _, m := range bar.menu() {
			if !m.disabled {
				more = append(more, stripAction{id: "ov-menu:" + m.id, label: m.label, do: m.action, keeps: bar.keeps})
			}
		}
	}
	for _, a := range append(slices.Clone(bar.actions), more...) {
		if u.stripButton(strip, a.id).Clicked(gtx) && a.do != nil {
			a.do()
			if !a.keeps {
				v.deck.decided(u, v, s.it.PaneID, strings.ToLower(a.label))
			}
		}
	}
	noteInk := bar.noteInk
	if noteInk == (colour{}) {
		noteInk = theme.TextDim
	}
	return layout.UniformInset(28).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUIMedium, theme.TextSizeDisplay, theme.Text, bar.text)
				l.MaxLines = 3
				return u.area("overview-mcp:title", l.Layout)(gtx)
			}),
		}
		if bar.note != "" {
			children = append(children, vspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeNote, noteInk, bar.note)
				l.MaxLines = 3
				return u.area("overview-mcp:note", l.Layout)(gtx)
			}))
		}
		for _, a := range slices.Backward(bar.actions) {
			if a.tip != "" && (a.primary || a.chord != "" || bar.noteInk != (colour{})) {
				children = append(children, vspace(theme.PadSmall), layout.Rigid(u.noteColour(a.tip, theme.TextDim)))
				break
			}
		}
		children = append(children, vspace(20), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(mcpButtonRow(u, strip, more)),
				layout.Rigid(mcpButtonRow(u, strip, bar.actions)),
			)
		}), layout.Flexed(1, layout.Spacer{}.Layout), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.lastLines(u, gtx, s, gtx.Dp(132))
		}))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

const ovPromptLinesMin unit.Dp = 320

func (v *overviewView) promptBody(u *UI, gtx layout.Context, s *ovShown) layout.Dimensions {
	pane := s.it.PaneID
	u.promptSee(pane, promptOverview)
	st := u.promptStateOf(pane, promptOverview)
	prompt := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = 0
		return u.prompt(gtx, pane, promptOverview, true)
	}
	dims := layout.UniformInset(28).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if gtx.Constraints.Max.X >= gtx.Dp(promptMaxWidth+16+ovPromptLinesMin) {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(prompt),
				hspace(16),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return v.lastLines(u, gtx, s, gtx.Constraints.Max.Y)
				}),
			)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Flexed(1, prompt),
			vspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return v.lastLines(u, gtx, s, gtx.Dp(132))
			}),
		)
	})
	if st.answered {
		st.answered = false
		v.deck.decided(u, v, s.it.PaneID, "answered it")
	}
	return dims
}

func mcpButtonRow(u *UI, strip string, actions []stripAction) layout.Widget {
	var row []layout.FlexChild
	for _, a := range actions {
		a := a
		label := a.label
		if a.chord != "" {
			label += "  " + a.chord
		}
		btn := u.stripButton(strip, a.id)
		row = append(row, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.busyButton(gtx, btn, "overview-mcp:"+a.id, label, a.primary, a.busy)
			})
		}))
	}
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, row...)
	}
}
