package shipview

import (
	"strconv"

	"gioui.org/layout"
	"gioui.org/widget/material"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forward"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func forwardAsk(p *uiview.PromptDraw) bool {
	return p.A.Ref.Kind == core.AskClaude && core.ForwardsPort(p.A.Ask.Server, p.A.Ask.Tool)
}

func (u *ShipView) forwardField(p *uiview.PromptDraw) (text string, n int, ok bool) {
	w := p.W
	if !w.MacPortSet {
		w.MacPortSet = true
		w.MacPort.SingleLine, w.MacPort.Submit = true, true
		w.MacPort.Filter = "0123456789"
		w.MacPort.SetText(strconv.Itoa(p.A.Ask.MacPort))
	}
	text = w.MacPort.Text()
	n, _, _, ok = forward.CheckMacPort(text)
	return text, n, ok
}

func (u *ShipView) forwardHint(p *uiview.PromptDraw) forward.FieldHint {
	x := p.A.Ask
	text, _, _ := u.forwardField(p)
	r, _ := u.PortForwardView(p.Caller).Row(x.Port)
	s := forward.Suggestion{MacPort: x.MacPort, Taken: x.Taken, Last: x.Last}
	listens := r.Listens || r.Port == 0
	return forward.HintOf(text, x.Port, forward.Localhost, s, listens, func(mac int) forward.FieldCheck {
		return u.PortForwardCheck(p.Caller, x.Port, mac)
	})
}

func (u *ShipView) forwardTitle(p *uiview.PromptDraw) string {
	_, n, ok := u.forwardField(p)
	if !ok {
		n = p.A.Ask.MacPort
	}
	return "forward port " + strconv.Itoa(p.A.Ask.Port) + " of its sandbox to " + forward.AddressWords(forward.Localhost, n) + " on this Mac"
}

func (u *ShipView) forwardSandboxWords(p *uiview.PromptDraw) string {
	x := p.A.Ask
	s := "port " + strconv.Itoa(x.Port) + " in " + u.State().PaneAgentName(p.Caller) + "'s sandbox"
	if _, wt, _, ok := u.State().Pane(p.Caller); ok && wt.RemEnv != "" {
		if h, ok := u.State().RemEnv(wt.RemEnv); ok {
			s += " on " + h.Name
		}
	}
	if x.Program != "" {
		s = x.Program + ", " + s
	}
	return s
}

func (u *ShipView) forwardRows(gtx layout.Context, p *uiview.PromptDraw) []asksheet.Row {
	hint := u.forwardHint(p)
	sub := u.forwardSandboxWords(p)
	switch {
	case hint.Refused:
		sub += " · " + hint.Words
	case p.A.Ask.Was != "":
		sub += " · now at " + p.A.Ask.Was + ": that address closes"
	case hint.Words != "":
		sub += " · " + hint.Words
	}
	ed := &p.W.MacPort
	field := func(gtx layout.Context) layout.Dimensions {
		u.TextField(ed, uiview.AreaPane)
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.Text, forward.Localhost+":").Layout),
			kit.Hspace(4),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(64), gtx.Dp(64)
				border := theme.BorderLight
				if gtx.Source.Focused(ed) {
					border = theme.Accent
				}
				return u.InputBox(gtx, border, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					es := material.Editor(u.Th.Theme, ed, "")
					es.Font, es.TextSize, es.Color, es.SelectionColor = theme.FontMono, theme.TextSizeNote, theme.Text, theme.TextSelection
					return u.Area(p.Id+":mac-port", es.Layout)(gtx)
				})
			}),
			kit.Hspace(4),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.Text, "on this Mac").Layout),
		)
	}
	return []asksheet.Row{
		{ID: "reaches", Kind: "Reaches", Field: field, Sub: sub, SubCaution: hint.Refused},
		{ID: "who-else", Kind: "Who else", Value: "Any program on this Mac reaches it at that address", Sub: "No other device does."},
	}
}

func (u *ShipView) forwardOff(p *uiview.PromptDraw, scope core.GrantScope) string {
	if hint := u.forwardHint(p); hint.Refused {
		return hint.Words
	}
	if scope == core.ScopeSpace {
		_, n, _ := u.forwardField(p)
		return core.ForwardRuleWhy(p.A.Ask.Port, n)
	}
	return ""
}
