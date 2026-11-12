package ui

import (
	"fmt"
	"image"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type agentSignsOf struct {
	st           *rowState
	ag           *core.Agent
	shown        core.Status
	share        float64
	shareCol     bool
	limitAccount string
	resume       bool
}

func (u *UI) agentSigns(gtx layout.Context, s agentSignsOf) layout.Dimensions {
	st, ag := s.st, s.ag
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.agentBadges(gtx, st, *ag, s.shown)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if len(ag.Outbox) == 0 {
				return layout.Dimensions{}
			}
			text := fmt.Sprintf("%d queued", len(ag.Outbox))
			if ag.Held() {
				text = fmt.Sprintf("%d held", len(ag.Outbox))
			}
			return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, u.area(st.agentIDsOf(ag.ID).outbox, u.label(theme.FontUI, theme.TextSizeNote, theme.StatusColor(core.Working), text).Layout))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !s.shareCol && s.limitAccount == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(agentShareColumn)
				return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					if s.limitAccount != "" {
						return u.hoverArea(gtx, &st.shareTip, u.area(st.agentIDsOf(ag.ID).limit, func(gtx layout.Context) layout.Dimensions {
							ink := theme.Mix(theme.Surface, theme.Danger, 0.65)
							px := gtx.Dp(theme.IconToolbar)
							u.strokes.glyph(gtx, strokeBarricade, px, float32(px)*1.7/24, ink)
							return layout.Dimensions{Size: image.Pt(px, px)}
						}))
					}
					if s.share < core.UsageShareNotable {
						return layout.Dimensions{}
					}
					return u.hoverArea(gtx, &st.shareTip, u.shareLabel(st.agentIDsOf(ag.ID).share, s.share))
				})
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			col := agentAgeColumn
			if s.shareCol {
				col += agentDialRoom
			}
			if s.resume {
				if s.shareCol {
					return layout.Dimensions{Size: image.Pt(gtx.Dp(col), 0)}
				}
				return layout.Dimensions{}
			}
			return u.agentAge(gtx, st, *ag, s.shown, col)
		}),
	)
}

func (u *UI) agentSignsTips(gtx layout.Context, s agentSignsOf, anchor image.Point) {
	u.agentBadgesTip(gtx, s.st, *s.ag, s.shown, anchor)
	if s.st.shareTip.showing(gtx.Now) && (s.limitAccount != "" || s.share >= core.UsageShareNotable) && u.modal() == "" {
		if s.limitAccount != "" {
			u.tooltipBox(gtx, "tooltip:agent-limit:"+string(s.ag.ID), anchor, tipRight, 320,
				u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, "No usage left on "+s.limitAccount).Layout)
			return
		}
		u.tooltipBox(gtx, "tooltip:agent-share:"+string(s.ag.ID), anchor, tipRight, 380, func(gtx layout.Context) layout.Dimensions {
			return u.agentShareBox(gtx, *s.ag)
		})
	}
}
