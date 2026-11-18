package settingsview

import (
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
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
	var c core.SetBetaFeatures
	for i, f := range core.BetaFeatures {
		if !s.BetaOn[i].Value {
			c.Off = append(c.Off, f)
		}
	}
	return c
}
