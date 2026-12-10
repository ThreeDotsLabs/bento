package windowview

import (
	"fmt"
	"image"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type agentSignsOf struct {
	st           *RowState
	ag           *core.Agent
	shown        core.Status
	share        float64
	limitAccount string
	resume       bool
	signed       bool
}

const agentSignGap unit.Dp = 6

func (s agentSignsOf) shareColumn() bool {
	return s.limitAccount == "" && s.share >= core.UsageShareNotable
}

func (u *WindowView) agentStarting(ag *core.Agent) bool {
	_, _, p, ok := u.State().Pane(ag.PaneID)
	return ok && (p.StartUnderway() || p.Starting.Active()) && !uiview.NotTyped(p)
}

func (u *WindowView) agentStartingMark(gtx layout.Context, st *RowState, ag core.Agent, col unit.Dp) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Dp(col)
	id := st.agentIDsOf(ag.ID).starting
	dims := u.HoverArea(gtx, &st.startTip, func(gtx layout.Context) layout.Dimensions {
		return layout.E.Layout(gtx, u.Area(id, u.Loader(theme.TextDim, uiview.LoaderSmall)))
	})
	if _, _, pane, ok := u.State().Pane(ag.PaneID); ok && st.startTip.Showing(gtx.Now) && u.Modal() == "" {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Truncate(time.Second).Add(time.Second)})
		u.TooltipBox(gtx, "tooltip:"+id, dims.Size, kit.TipRight, 280, u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, StartingTip(pane, gtx.Now)).Layout)
	}
	return dims
}

func StartingTip(pane core.Pane, now time.Time) string {
	words := "Starting"
	for _, steps := range [][]core.StartStep{pane.Sandbox.Steps, pane.Starting.Steps} {
		for _, step := range steps {
			if step.State == core.StepNow && (step.Name != core.StepWaiting || pane.Starting.Held) {
				words = step.Name
			}
		}
	}
	if !pane.Starting.Active() {
		return words
	}
	return words + " · " + core.WaitClockOf(now.Sub(pane.Starting.Began))
}

func (u *WindowView) agentSigns(gtx layout.Context, s agentSignsOf) layout.Dimensions {
	st, ag := s.st, s.ag
	starting := u.agentStarting(ag)
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			dims := u.agentBadges(gtx, st, *ag, s.shown)
			s.signed = dims.Size.X > 0
			return dims
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if len(ag.Outbox) == 0 || starting {
				return layout.Dimensions{}
			}
			text := fmt.Sprintf("%d queued", len(ag.Outbox))
			if ag.Held() {
				text = fmt.Sprintf("%d held", len(ag.Outbox))
			}
			if _, _, p, ok := u.State().Pane(ag.PaneID); ok && uiview.NotTyped(p) {
				text = fmt.Sprintf("%d not typed", len(ag.Outbox))
			}
			s.signed = true
			return layout.Inset{Left: agentSignGap, Right: agentSignGap}.Layout(gtx, u.Area(st.agentIDsOf(ag.ID).outbox, u.Label(theme.FontUI, theme.TextSizeNote, theme.StatusColor(core.Working), text).Layout))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.agentRemEnvMark(gtx, s)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if s.limitAccount == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Right: agentSignGap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.HoverArea(gtx, &st.shareTip, u.Area(st.agentIDsOf(ag.ID).limit, func(gtx layout.Context) layout.Dimensions {
					ink := theme.Mix(theme.Surface, theme.Danger, 0.65)
					px := gtx.Dp(kit.BadgeGlyph)
					u.Strokes.Glyph(gtx, kit.FillBarricade, px, kit.BadgeStrokeWidth(px), ink)
					return layout.Dimensions{Size: kit.GlyphSize(kit.FillBarricade, px)}
				}))
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !s.shareColumn() {
				return layout.Dimensions{}
			}
			return layout.Inset{Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(agentShareColumn)
				return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.HoverArea(gtx, &st.shareTip, u.ShareLabel(st.agentIDsOf(ag.ID).share, s.share))
				})
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			col := agentAgeColumn
			if s.shareColumn() {
				col += agentDialRoom
			}
			if s.resume {
				if s.shareColumn() {
					return layout.Dimensions{Size: image.Pt(gtx.Dp(col), 0)}
				}
				return layout.Dimensions{}
			}
			if starting {
				return u.agentStartingMark(gtx, st, *ag, col)
			}
			return u.agentAge(gtx, st, *ag, s.shown, col)
		}),
	)
}

func (u *WindowView) agentSignsTips(gtx layout.Context, s agentSignsOf, anchor image.Point) {
	u.agentBadgesTip(gtx, s.st, *s.ag, s.shown, anchor)
	u.agentRemEnvTip(gtx, s, anchor)
	if s.st.shareTip.Showing(gtx.Now) && (s.limitAccount != "" || s.share >= core.UsageShareNotable) && u.Modal() == "" {
		if s.limitAccount != "" {
			u.TooltipBox(gtx, "tooltip:agent-limit:"+string(s.ag.ID), anchor, kit.TipRight, 320,
				u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, "No usage left on "+s.limitAccount).Layout)
			return
		}
		u.TooltipBox(gtx, "tooltip:agent-share:"+string(s.ag.ID), anchor, kit.TipRight, 380, func(gtx layout.Context) layout.Dimensions {
			return u.AgentShareBox(gtx, *s.ag)
		})
	}
}
