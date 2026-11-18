package core

import (
	"slices"
	"time"
)

type GeneratedLabel struct {
	Paths   []string        `json:"paths"`
	Command string          `json:"command,omitempty"`
	Files   []GeneratedFile `json:"files,omitempty"`
	Team    bool            `json:"team,omitempty"`
}

func (l GeneratedLabel) Script() Script {
	name := ""
	if len(l.Paths) > 0 {
		name = l.Paths[0]
	}
	return GeneratorScript(name, l.Command)
}

func GeneratorScript(glob, command string) Script {
	return Script{Kind: ScriptGenerator, Name: glob, Key: "review.patterns", Text: command}
}

type GeneratedFile struct {
	Path   string `json:"path"`
	Header string `json:"header,omitempty"`
	Attr   string `json:"attr,omitempty"`
}

func (f GeneratedFile) Confirmed() bool { return f.Header != "" || f.Attr != "" }

const FactGenerated FactKind = "generated"

func (c ApprovalCard) ShipGenerated() []GeneratedLabel {
	for _, it := range c.Items {
		if it.Kind == KindCommit && it.Step != nil {
			return it.Step.Generated
		}
	}
	return nil
}

func (c ApprovalCard) GeneratedOf(path string) (GeneratedLabel, GeneratedFile, bool) {
	for _, l := range c.ShipGenerated() {
		if i := slices.IndexFunc(l.Files, func(f GeneratedFile) bool { return f.Path == path }); i >= 0 {
			return l, l.Files[i], true
		}
	}
	return GeneratedLabel{}, GeneratedFile{}, false
}

type RegenResult struct {
	Running                bool
	Asking                 bool
	Proposal               int
	Differ, Missing, Extra []string
	Same                   int
	Where                  string
	Err, Output            string
	At                     time.Time
}

func (r RegenResult) Changed() []string {
	return append(append(append([]string(nil), r.Differ...), r.Missing...), r.Extra...)
}

type Regenerate struct {
	CardID ID
	Label  int
}

type CancelRegenerate struct {
	CardID ID
	Label  int
}

type RegenDone struct {
	CardID ID
	Label  int
	Result RegenResult
}

type RegenerateRequested struct {
	CardID ID
	Label  int
}

type RegenerateCancelled struct {
	CardID ID
	Label  int
}

func (Regenerate) isCommand()        {}
func (CancelRegenerate) isCommand()  {}
func (RegenDone) isCommand()         {}
func (RegenerateRequested) isEvent() {}
func (RegenerateCancelled) isEvent() {}

func (s *State) RegenOf(card ApprovalCard, label int) (RegenResult, bool) {
	runs := s.Regen[card.ID]
	if label < 0 || label >= len(runs) || runs[label].Proposal != card.Proposal || runs[label].At.IsZero() && !runs[label].Running {
		return RegenResult{}, false
	}
	return runs[label], true
}

func (a *applier) applyRegen(cmd Command) error {
	switch c := cmd.(type) {
	case Regenerate:
		card := a.s.card(c.CardID)
		if card == nil || !card.IsShip() {
			return NotFoundError{"ship card", c.CardID}
		}
		labels := card.ShipGenerated()
		if c.Label < 0 || c.Label >= len(labels) || labels[c.Label].Command == "" {
			return ValidationError{"the agent gave no command for these files: nothing to run again"}
		}
		if r, ok := a.s.RegenOf(*card, c.Label); ok && r.Running {
			return nil
		}
		a.setRegen(card, c.Label, RegenResult{Running: true, Proposal: card.Proposal})
		a.emit(RegenerateRequested(c))
		return nil
	case CancelRegenerate:
		card := a.s.card(c.CardID)
		if card == nil {
			return NotFoundError{"ship card", c.CardID}
		}
		if r, ok := a.s.RegenOf(*card, c.Label); !ok || !r.Running {
			return nil
		}
		a.setRegen(card, c.Label, RegenResult{Proposal: card.Proposal, Err: "you stopped it", At: a.now})
		a.emit(RegenerateCancelled(c))
		return nil
	case SetShipScan:
		return a.applyShipScan(c)
	case RegenDone:
		card := a.s.card(c.CardID)
		if card == nil {
			return nil
		}
		if c.Result.At.IsZero() {
			c.Result.At = a.now
		}
		a.setRegen(card, c.Label, c.Result)
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) setRegen(card *ApprovalCard, label int, r RegenResult) {
	if a.s.Regen == nil {
		a.s.Regen = map[ID][]RegenResult{}
	}
	runs := slices.Clone(a.s.Regen[card.ID])
	for len(runs) <= label {
		runs = append(runs, RegenResult{})
	}
	runs[label] = r
	a.s.Regen[card.ID] = runs
	a.emit(ApprovalsChanged{card.ID})
}
