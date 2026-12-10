package settingsview

import (
	"image/color"
	"slices"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func SandboxFeature(t core.SandboxType) (core.BetaFeature, bool) {
	if t == core.SandboxVM {
		return core.BetaPrivateVM, true
	}
	return "", false
}

const BetaMarkGap = uiview.BetaMarkGap

func (s *SettingsState) loadBeta(st core.Settings) {
	s.BetaOn = make([]widget.Bool, len(core.BetaFeatures))
	for i, f := range core.BetaFeatures {
		s.BetaOn[i].Value = st.Beta(f)
	}
}

func (s *SettingsState) betaChanged(st core.Settings) bool {
	for i, f := range core.BetaFeatures {
		if i < len(s.BetaOn) && s.BetaOn[i].Value != st.Beta(f) {
			return true
		}
	}
	return false
}

func (s *SettingsState) betaCommand() core.SetBetaFeatures {
	return core.BetaSwitches(func(f core.BetaFeature) bool {
		i := slices.Index(core.BetaFeatures, f)
		return i < len(s.BetaOn) && s.BetaOn[i].Value
	})
}

func pageBeta(p uiview.SettingsPage) (core.BetaFeature, bool) {
	if p == uiview.PageRemEnvs {
		return core.BetaRemoteEnvs, true
	}
	return "", false
}

func (u *SettingsView) navBetaMark(gtx layout.Context, f core.BetaFeature, on bool, ink color.NRGBA) layout.Dimensions {
	if !on {
		ink = theme.BetaInk
	}
	return u.BetaMarkPlain(gtx, f, ink)
}
