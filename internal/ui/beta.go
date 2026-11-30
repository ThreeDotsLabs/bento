package ui

import (
	"gioui.org/layout"
	"gioui.org/unit"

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
	}
	return true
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
	return kit.AreaWith(gtx, u.Tag(id), id, func(gtx layout.Context) layout.Dimensions {
		h := gtx.Dp(betaMarkHeight)
		gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
		gtx.Constraints.Min.X = 0
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				r := gtx.Dp(theme.Radius)
				kit.FillRoundRect(gtx, gtx.Constraints.Min, theme.BetaFill, r)
				u.StrokeRoundRect(gtx, gtx.Constraints.Min, theme.BetaEdge, r)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 4, Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.Y = 0
							return flaskGlyph.layout(gtx, gtx.Dp(10), theme.BetaInk)
						}),
						kit.Hspace(3),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.Y = 0
							return u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.BetaInk, "Beta").Layout(gtx)
						}),
					)
				})
			},
		)
	})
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
	if f == core.BetaPrivateVM {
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
	if f == core.BetaPrivateVM {
		return "A space's agents in a virtual machine of its own, with its own Docker."
	}
	return ""
}
