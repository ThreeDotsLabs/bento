package core

import (
	"slices"
	"time"
)

type BetaFeature string

const BetaPrivateVM BetaFeature = "private-vm"

const BetaRemoteEnvs BetaFeature = "remote-environments"

var BetaFeatures = []BetaFeature{BetaPrivateVM}

var betaDefaults = map[BetaFeature]bool{
	BetaPrivateVM: true,
}

func (f BetaFeature) OnByDefault() bool { return betaDefaults[f] }

func BetaKey(f BetaFeature) string { return BetaKeyPrefix + string(f) }

const BetaKeyPrefix = "beta."

func (f BetaFeature) InSentence() string {
	return "the " + f.Name()
}

func (f BetaFeature) Name() string {
	switch f {
	case BetaPrivateVM:
		return "Private VM sandbox"
	case BetaRemoteEnvs:
		return "Remote environments"
	}
	return string(f)
}

func (s Settings) Beta(f BetaFeature) bool {
	if f.OnByDefault() {
		return !slices.Contains(s.BetaOff, f)
	}
	return slices.Contains(s.BetaOn, f)
}

type SetBetaFeatures struct{ Off, On []BetaFeature }

func (SetBetaFeatures) isCommand() {}

type HelperReading struct {
	Seq  uint64    `json:"seq,omitempty"`
	At   time.Time `json:"at,omitzero"`
	Term string    `json:"term,omitempty"`
}

type TookHelperUsage struct{ Last HelperReading }

func (TookHelperUsage) isCommand() {}

func (a *applier) applyBeta(cmd Command) error {
	if t, ok := cmd.(TookHelperUsage); ok {
		a.s.HelperUsageTaken = t.Last
		return nil
	}
	c, ok := cmd.(SetBetaFeatures)
	if !ok {
		return ErrUnknownCommand
	}
	a.s.Settings.BetaOff = knownBeta(c.Off, true)
	a.s.Settings.BetaOn = knownBeta(slices.DeleteFunc(slices.Clone(c.On), func(f BetaFeature) bool {
		return slices.Contains(c.Off, f)
	}), false)
	a.emit(SettingsChanged{})
	return nil
}

func (s *State) upgradeBeta() {
	s.Settings.BetaOff = knownBeta(s.Settings.BetaOff, true)
	s.Settings.BetaOn = knownBeta(s.Settings.BetaOn, false)
}

func knownBeta(fs []BetaFeature, on bool) []BetaFeature {
	var out []BetaFeature
	for _, f := range BetaFeatures {
		if f.OnByDefault() == on && slices.Contains(fs, f) {
			out = append(out, f)
		}
	}
	return out
}

func BetaSwitches(on func(BetaFeature) bool) SetBetaFeatures {
	var c SetBetaFeatures
	for _, f := range BetaFeatures {
		switch v := on(f); {
		case f.OnByDefault() && !v:
			c.Off = append(c.Off, f)
		case !f.OnByDefault() && v:
			c.On = append(c.On, f)
		}
	}
	return c
}

func (s *State) KeptShells() int {
	n := 0
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		for i := range sp.Worktrees {
			wt := &sp.Worktrees[i]
			for i := range wt.Tabs {
				tab := &wt.Tabs[i]
				for i := range tab.Panes {
					p := &tab.Panes[i]
					if p.Kind == PaneShell && p.HelperTerm != "" {
						n++
					}
				}
			}
		}
	}
	s.EachTerminalPane(func(_ *Tab, p *Pane) {
		if p.HelperTerm != "" {
			n++
		}
	})
	return n
}

func (s *State) RemEnvAgents() []Agent {
	var out []Agent
	for _, ag := range s.Agents {
		_, wt, p, ok := s.Pane(ag.PaneID)
		if ok && s.WorktreePlace(wt).ServerKeepsItsPrograms() && p.RemEnvTerm != "" && p.JoinedFrom == "" && p.Ended == nil && !p.RemEnvEnded {
			out = append(out, ag)
		}
	}
	return out
}

func (s *State) KeptAgents() []Agent {
	var out []Agent
	for _, ag := range s.Agents {
		if s.keptByHelper(&ag) {
			out = append(out, ag)
		}
	}
	return out
}

func (s *State) KeptPanes() []Pane {
	var out []Pane
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		for i := range sp.Worktrees {
			wt := &sp.Worktrees[i]
			for i := range wt.Tabs {
				tab := &wt.Tabs[i]
				for i := range tab.Panes {
					p := &tab.Panes[i]
					if p.HelperTerm != "" {
						out = append(out, *p)
					}
				}
			}
		}
	}
	s.EachTerminalPane(func(_ *Tab, p *Pane) {
		if p.HelperTerm != "" {
			out = append(out, *p)
		}
	})
	return out
}
