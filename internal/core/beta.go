package core

import "slices"

type BetaFeature string

const (
	BetaConcierge BetaFeature = "concierge"
	BetaOverview  BetaFeature = "overview"
	BetaPrivateVM BetaFeature = "private-vm"
	BetaMCP       BetaFeature = "mcp"
	BetaConfigure BetaFeature = "configure"
	BetaDemo      BetaFeature = "demo"
	BetaTools     BetaFeature = "tools"
)

var BetaFeatures = []BetaFeature{BetaConcierge, BetaOverview, BetaPrivateVM, BetaMCP, BetaConfigure, BetaDemo, BetaTools}

func (f BetaFeature) OnOutOfTheBox() bool {
	return f != BetaMCP && f != BetaConfigure && f != BetaTools
}

func (f BetaFeature) Name() string {
	switch f {
	case BetaConcierge:
		return "Concierge"
	case BetaOverview:
		return "Overview"
	case BetaPrivateVM:
		return "Private VM sandbox"
	case BetaMCP:
		return "MCP through bento"
	case BetaConfigure:
		return "Configure with the Concierge"
	case BetaDemo:
		return "The demo"
	case BetaTools:
		return "Tools catalogue"
	}
	return string(f)
}

func (s Settings) Beta(f BetaFeature) bool {
	switch {
	case slices.Contains(s.BetaOn, f):
		return true
	case slices.Contains(s.BetaOff, f):
		return false
	}
	return f.OnOutOfTheBox()
}

type SetBetaFeatures struct{ Off []BetaFeature }

func (SetBetaFeatures) isCommand() {}

func (a *applier) applyBeta(cmd Command) error {
	c, ok := cmd.(SetBetaFeatures)
	if !ok {
		return ErrUnknownCommand
	}
	for _, f := range c.Off {
		if !slices.Contains(BetaFeatures, f) {
			return ValidationError{"no beta feature is called " + string(f)}
		}
	}
	var on, off []BetaFeature
	for _, f := range BetaFeatures {
		switch {
		case slices.Contains(c.Off, f):
			off = append(off, f)
		case !f.OnOutOfTheBox():
			on = append(on, f)
		}
	}
	a.s.Settings.BetaOn, a.s.Settings.BetaOff = on, off
	a.emit(SettingsChanged{})
	return nil
}
