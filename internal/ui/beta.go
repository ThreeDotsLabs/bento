package ui

import (
	"image/color"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) Beta(f core.BetaFeature) bool { return u.state.Settings.Beta(f) }

func (u *UI) ActionOn(act keymap.Action) bool {
	switch act {
	case keymap.EndBudgetWhile:
		return u.state.While != nil
	case keymap.DismissAllNotifications:
		return len(u.ShownPings()) > 0
	case keymap.HideChangedLines:
		return u.state.Settings.ChangedLinesShown
	case keymap.ShowChangedLines:
		return !u.state.Settings.ChangedLinesShown
	case keymap.EngineStart, keymap.EngineDontStart, keymap.EngineOpen, keymap.EngineInterruptAll, keymap.EngineRestart, keymap.RemEnvTryAgain:
		_, ok := engineActionCmd(u.state, act, time.Now())
		return ok
	case keymap.RemoveRemEnv:
		_, ok := u.activeRemEnv()
		return ok
	case keymap.ChangeRemEnvFolder:
		h, ok := u.activeRemEnv()
		return ok && (remEnvFolderGrey(h) == "" || u.remEnvAwayWhy(h) != "")
	case keymap.UpdateRemEnv:
		h, ok := u.activeRemEnv()
		return ok && u.remEnvUpdateDue(h)
	case keymap.UpdateRemEnvs:
		return len(u.remEnvsDue()) > 0
	case keymap.RemoveRemEnvServer, keymap.ShowRemEnvConversations:
		h, ok := u.activeRemEnv()
		return ok && h.Revision != 0
	}
	return true
}

func (u *UI) ActionWhy(act keymap.Action) string {
	switch act {
	case keymap.AgentFork, keymap.AgentRestart, keymap.AgentRestartFresh:
		if _, _, ok := u.ActiveAgent(); !ok {
			return NoAgentInView
		}
	case keymap.RemoveRemEnvServer:
		if h, ok := u.activeRemEnv(); ok {
			return u.remEnvServerWhy(h)
		}
	case keymap.UpdateRemEnv, keymap.ChangeRemEnvFolder:
		if h, ok := u.activeRemEnv(); ok {
			return u.remEnvAwayWhy(h)
		}
	}
	return ""
}

func (u *UI) SandboxTypeOffered(t, keep core.SandboxType) bool {
	if !sandbox.OnThisOS(t) {
		return false
	}
	f, ok := settingsview.SandboxFeature(t)
	return !ok || u.Beta(f) || t == keep
}

func (u *UI) SandboxTypeName(t core.SandboxType, w layout.Widget) layout.Widget {
	if f, ok := settingsview.SandboxFeature(t); ok {
		return u.WithBetaMark(f, w)
	}
	return w
}

func sandboxBetaWord(t core.SandboxType) string {
	if _, ok := settingsview.SandboxFeature(t); ok {
		return "Beta"
	}
	return ""
}

func (u *UI) BetaMark(gtx layout.Context, f core.BetaFeature) layout.Dimensions {
	id := betaLabel(f)
	t := u.Tip("tooltip:" + id)
	mark, c := u.betaFeedback(f)
	open := func() {
		u.OpenShareFeedback(core.FeedbackPlace{From: core.FeedbackFromBeta}, func(facts *core.FeedbackFacts) { facts.Feature = f.Name() })
	}
	if mark.Clicked(gtx) {
		open()
	}
	dims := u.HoverArea(gtx, t, func(gtx layout.Context) layout.Dimensions {
		return u.Ringed(gtx, mark, kit.ButtonRadius(gtx), func(gtx layout.Context) layout.Dimensions {
			return mark.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.betaMarkFace(gtx, id) })
		})
	})
	if t.Showing(gtx.Now) {
		if c.Clicked(gtx) {
			open()
		}
		u.StickyTooltipBox(gtx, t, "tooltip:"+id, dims.Size, kit.TipBelow, 320, func(gtx layout.Context) layout.Dimensions {
			return uiview.FlowRow(gtx, 4, 2,
				u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, "Beta. Tell us how it works for you:").Layout,
				func(gtx layout.Context) layout.Dimensions { return u.Link(gtx, c, id+":feedback", "Share Feedback…") })
		})
	}
	return dims
}

func (u *UI) betaFeedback(f core.BetaFeature) (mark, link *widget.Clickable) {
	if u.fbBeta == nil {
		u.fbBeta = map[core.BetaFeature]*[2]widget.Clickable{}
	}
	c := u.fbBeta[f]
	if c == nil {
		c = &[2]widget.Clickable{}
		u.fbBeta[f] = c
	}
	return &c[0], &c[1]
}

func (u *UI) BetaMarkPlain(gtx layout.Context, f core.BetaFeature, ink color.NRGBA) layout.Dimensions {
	id := betaLabel(f)
	return u.Area(id, func(gtx layout.Context) layout.Dimensions { return u.betaMarkPill(gtx, ink) })(gtx)
}

func (u *UI) betaMarkFace(gtx layout.Context, id string) layout.Dimensions {
	return kit.AreaWith(gtx, u.Tag(id), id, func(gtx layout.Context) layout.Dimensions { return u.betaMarkPill(gtx, theme.BetaInk) })
}

func (u *UI) betaMarkPill(gtx layout.Context, ink color.NRGBA) layout.Dimensions {
	h := gtx.Dp(betaMarkHeight)
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
	gtx.Constraints.Min.X = 0
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			kit.TagFace(gtx, gtx.Constraints.Min, ink)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 4, Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.Y = 0
						return flaskGlyph.layout(gtx, gtx.Dp(10), ink)
					}),
					kit.Hspace(3),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.Y = 0
						return u.Label(theme.FontUIBold, theme.TextSizeSmall, ink, "Beta").Layout(gtx)
					}),
				)
			})
		},
	)
}

const betaMarkHeight unit.Dp = 16

func betaLabel(f core.BetaFeature) string { return "beta:" + string(f) }

func (u *UI) WithBetaMark(f core.BetaFeature, w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(w),
			kit.Hspace(settingsview.BetaMarkGap),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.BetaMark(gtx, f) }),
		)
	}
}

func (u *UI) BetaMarkWidth(gtx layout.Context) int {
	return gtx.Dp(4+10+3+6) + u.TextWidth(gtx, theme.FontUIBold, theme.TextSizeSmall, "Beta")
}

func betaAbout(f core.BetaFeature) string {
	switch f {
	case core.BetaPrivateVM:
		return "A space's agents in a virtual machine of its own, with its own Docker. Off, new spaces and sandbox pickers no longer offer it; a space already in one keeps it."
	}
	return ""
}

func (u *UI) BetaPage(gtx layout.Context) layout.Dimensions {
	b := u.NewRows(uiview.PageBeta)
	u.BetaRows(b)
	return u.LayoutRows(gtx, b)
}

func (u *UI) BetaRows(b *settingsview.PageRows) {
	s := &u.Settings
	b.Group("beta", "Beta features", nil)
	for i, f := range core.BetaFeatures {
		id := "settings:beta:" + string(f)
		on := &s.BetaOn[i]
		r := settingsview.LookRow{ID: id, Label: f.Name(), Line: betaLine(f),
			Control: func(gtx layout.Context) layout.Dimensions { return u.Switch(gtx, id, on) }}
		b.Row(r, "Built and in daily use, but its shape still changes; off, bento works as if it weren't there. "+betaAbout(f))
	}
}

func betaLine(f core.BetaFeature) string {
	switch f {
	case core.BetaPrivateVM:
		return "A space's agents in a virtual machine of its own, with its own Docker."
	}
	return ""
}

const NoAgentInView = "No agent in view: open an agent's tab first"
