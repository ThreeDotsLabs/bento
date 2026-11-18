package core

import "slices"

type BetaFeature string

const BetaPrivateVM BetaFeature = "private-vm"

var BetaFeatures = []BetaFeature{BetaPrivateVM}

func BetaKey(f BetaFeature) string { return BetaKeyPrefix + string(f) }

const BetaKeyPrefix = "beta."

func (f BetaFeature) InSentence() string { return "the " + f.Name() }

func (f BetaFeature) Name() string {
	if f == BetaPrivateVM {
		return "Private VM sandbox"
	}
	return string(f)
}

func (s Settings) Beta(f BetaFeature) bool { return !slices.Contains(s.BetaOff, f) }

type SetBetaFeatures struct{ Off []BetaFeature }

func (SetBetaFeatures) isCommand() {}

func (a *applier) applyBeta(cmd Command) error {
	c, ok := cmd.(SetBetaFeatures)
	if !ok {
		return ErrUnknownCommand
	}
	a.s.Settings.BetaOff = knownBeta(c.Off)
	a.emit(SettingsChanged{})
	return nil
}

func (s *State) upgradeBeta() { s.Settings.BetaOff = knownBeta(s.Settings.BetaOff) }

func knownBeta(fs []BetaFeature) []BetaFeature {
	var out []BetaFeature
	for _, f := range BetaFeatures {
		if slices.Contains(fs, f) {
			out = append(out, f)
		}
	}
	return out
}
