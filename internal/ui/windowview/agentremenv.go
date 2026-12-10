package windowview

import (
	"image"

	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *WindowView) agentRemEnvMark(gtx layout.Context, s agentSignsOf) layout.Dimensions {
	h, down, ok := u.State().AgentRemEnvOf(s.ag)
	if !ok {
		return layout.Dimensions{}
	}
	ink, mark := theme.TextDim, ""
	_, notReached := u.State().NotReached(s.ag)
	switch {
	case notReached:
		ink, mark = theme.Danger, "not-reached"
	case down:
	case u.RemEnvOverloaded(h) != "":
		ink, mark = theme.Caution, "busy"
	}
	in := layout.Inset{Right: agentSignGap}
	if !s.signed {
		in.Left = agentSignGap
	}
	label := s.st.agentIDsOf(s.ag.ID).remEnvLabel(h.Name, mark)
	return in.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.HoverArea(gtx, &s.st.remEnvTip, u.Area(label, func(gtx layout.Context) layout.Dimensions {
			px := gtx.Dp(kit.BadgeGlyph)
			u.Strokes.Glyph(gtx, kit.FillServer, px, kit.BadgeStrokeWidth(px), ink)
			if notReached {
				kit.Strike(gtx, px, ink)
			}
			return layout.Dimensions{Size: image.Pt(px, px)}
		}))
	})
}

func (u *WindowView) agentRemEnvTip(gtx layout.Context, s agentSignsOf, anchor image.Point) {
	if !s.st.remEnvTip.Showing(gtx.Now) || u.Modal() != "" {
		return
	}
	if _, _, ok := u.State().AgentRemEnvOf(s.ag); !ok {
		return
	}
	ag := *s.ag
	u.TooltipBox(gtx, "tooltip:agent-remenv:"+string(ag.ID), anchor, kit.TipRight, 380, func(gtx layout.Context) layout.Dimensions {
		return u.AgentRemEnvBox(gtx, ag)
	})
}
