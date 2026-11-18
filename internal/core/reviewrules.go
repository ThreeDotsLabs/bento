package core

import (
	"fmt"
	"slices"
	"strings"
)

type ReviewGroup string

const (
	GroupAbove  ReviewGroup = ""
	GroupNever  ReviewGroup = "never"
	GroupAlways ReviewGroup = "always"
)

const DefaultGroupAbove = 20

type ReviewSettings struct {
	Group             ReviewGroup                  `json:"group,omitempty"`
	GroupAbove        int                          `json:"groupAbove,omitempty"`
	KeepInPlace       bool                         `json:"keepInPlace,omitempty"`
	FoldedNotReviewed bool                         `json:"foldedNotReviewed,omitempty"`
	Rules             map[string]ReviewRuleSetting `json:"rules,omitempty"`
	SignalsOff        []string                     `json:"signalsOff,omitempty"`
}

type ReviewRuleSetting struct {
	Effect string `json:"effect"`
	Points int    `json:"points,omitempty"`
}

var (
	ReviewRuleNames   = []string{"identical", "generated", "lock", "vendored", "moved", "symlinks", "binary", "fixtures", "whitespace", "deleted"}
	ReviewEffects     = []string{"fold", "lower", "off"}
	ReviewSignalNames = []string{"size", "churn", "authors", "age", "kind"}
	ReviewKinds       = []string{"generated", "vendored", "lock", "fixture", "always-review"}
)

const MinReviewPoints = -20

func (r ReviewSettings) GroupsByImportance(n int) bool {
	switch r.Group {
	case GroupNever:
		return false
	case GroupAlways:
		return true
	}
	above := r.GroupAbove
	if above <= 0 {
		above = DefaultGroupAbove
	}
	return n > above
}

func (r ReviewSettings) SignalOn(name string) bool { return !slices.Contains(r.SignalsOff, name) }

type (
	SetReviewGrouping struct {
		Group ReviewGroup
		Above int
	}
	SetReviewKeepInPlace struct{ On bool }
	SetReviewCountFolded struct{ On bool }
	SetReviewRule        struct {
		Rule, Effect string
		Points       int
	}
	SetReviewSignal struct {
		Signal string
		On     bool
	}
	ResetReviewRules struct{}
)

type ReviewEditOp string

const (
	ReviewAddPattern     ReviewEditOp = "add-pattern"
	ReviewRemovePattern  ReviewEditOp = "remove-pattern"
	ReviewDisablePattern ReviewEditOp = "disable"
	ReviewEnablePattern  ReviewEditOp = "enable"
	ReviewSetRule        ReviewEditOp = "set-rule"
)

type EditSpaceReview struct {
	SpaceID ID
	Project bool
	Op      ReviewEditOp
	Glob    string
	Is      string
	Command string
	Rule    string
	Effect  string
	Points  int
}

type EditSpaceReviews struct {
	SpaceID ID
	Edits   []EditSpaceReview
	Done    *Notice
}

const ReviewNoticeKind = "review-pattern"

type SetSpaceReviewLayer struct {
	SpaceID ID
	Project bool
}

func (SetReviewGrouping) isCommand()    {}
func (SetReviewKeepInPlace) isCommand() {}
func (SetReviewCountFolded) isCommand() {}
func (SetReviewRule) isCommand()        {}
func (SetReviewSignal) isCommand()      {}
func (ResetReviewRules) isCommand()     {}
func (EditSpaceReview) isCommand()      {}
func (EditSpaceReviews) isCommand()     {}
func (SetSpaceReviewLayer) isCommand()  {}

type ReviewSettingsChanged struct{}

type SpaceReviewEditRequested struct {
	Path string
	Edit EditSpaceReview
}

type SpaceReviewEditsRequested struct {
	Path  string
	Cmd   EditSpaceReviews
	Edits []EditSpaceReview
	Done  *Notice
}

func (SpaceReviewEditsRequested) isEvent() {}
func (ReviewSettingsChanged) isEvent()     {}
func (SpaceReviewEditRequested) isEvent()  {}

func (a *applier) applyReviewRules(cmd Command) error {
	r := &a.s.Settings.Review
	switch c := cmd.(type) {
	case SetReviewGrouping:
		if c.Group != GroupAbove && c.Group != GroupNever && c.Group != GroupAlways {
			return ValidationError{fmt.Sprintf("unknown grouping %q", c.Group)}
		}
		if c.Above < 0 {
			return ValidationError{"the file count must not be negative"}
		}
		r.Group, r.GroupAbove = c.Group, c.Above
	case SetReviewKeepInPlace:
		r.KeepInPlace = c.On
	case SetReviewCountFolded:
		r.FoldedNotReviewed = !c.On
	case SetReviewRule:
		if err := checkReviewRule(c.Rule, c.Effect, c.Points); err != nil {
			return err
		}
		if c.Effect == "" {
			delete(r.Rules, c.Rule)
			if len(r.Rules) == 0 {
				r.Rules = nil
			}
			break
		}
		if r.Rules == nil {
			r.Rules = map[string]ReviewRuleSetting{}
		}
		points := c.Points
		if c.Effect != "lower" {
			points = 0
		}
		r.Rules[c.Rule] = ReviewRuleSetting{Effect: c.Effect, Points: points}
	case SetReviewSignal:
		if !slices.Contains(ReviewSignalNames, c.Signal) {
			return ValidationError{fmt.Sprintf("unknown signal %q", c.Signal)}
		}
		r.SignalsOff = slices.DeleteFunc(r.SignalsOff, func(s string) bool { return s == c.Signal })
		if !c.On {
			r.SignalsOff = append(r.SignalsOff, c.Signal)
		}
		if len(r.SignalsOff) == 0 {
			r.SignalsOff = nil
		}
	case ResetReviewRules:
		r.Rules, r.SignalsOff = nil, nil
	case EditSpaceReview:
		return a.editSpaceReview(c)
	case EditSpaceReviews:
		return a.editSpaceReviews(c)
	case SetSpaceReviewLayer:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		sp.ReviewProject = c.Project
		a.emit(SettingsChanged{})
		return nil
	default:
		return ErrUnknownCommand
	}
	a.emit(SettingsChanged{})
	a.emit(ReviewSettingsChanged{})
	return nil
}

func (a *applier) editSpaceReview(c EditSpaceReview) error {
	sp := a.s.space(c.SpaceID)
	if sp == nil {
		return NotFoundError{"space", c.SpaceID}
	}
	if err := checkSpaceReviewEdit(c); err != nil {
		return err
	}
	a.emit(SpaceReviewEditRequested{Path: sp.Path, Edit: c})
	return nil
}

func (a *applier) editSpaceReviews(c EditSpaceReviews) error {
	sp := a.s.space(c.SpaceID)
	if sp == nil {
		return NotFoundError{"space", c.SpaceID}
	}
	if len(c.Edits) == 0 {
		return ValidationError{"no review edit"}
	}
	edits := make([]EditSpaceReview, len(c.Edits))
	for i, e := range c.Edits {
		e.SpaceID = c.SpaceID
		if err := checkSpaceReviewEdit(e); err != nil {
			return err
		}
		edits[i] = e
	}
	a.emit(SpaceReviewEditsRequested{Path: sp.Path, Cmd: c, Edits: edits, Done: c.Done})
	return nil
}

func checkSpaceReviewEdit(c EditSpaceReview) error {
	switch c.Op {
	case ReviewAddPattern, ReviewRemovePattern, ReviewDisablePattern, ReviewEnablePattern:
		glob := strings.TrimSpace(c.Glob)
		if strings.TrimPrefix(glob, "!") == "" {
			return ValidationError{"the pattern is empty"}
		}
		if c.Op == ReviewAddPattern && !strings.HasPrefix(glob, "!") && !slices.Contains(ReviewKinds, c.Is) {
			return ValidationError{fmt.Sprintf("unknown kind %q", c.Is)}
		}
		if strings.TrimSpace(c.Command) != "" && (c.Op != ReviewAddPattern || c.Is != "generated" || strings.HasPrefix(glob, "!")) {
			return ValidationError{"a command goes with a pattern of generated files only: it is the command that made them"}
		}
	case ReviewSetRule:
		if err := checkReviewRule(c.Rule, c.Effect, c.Points); err != nil {
			return err
		}
	default:
		return ValidationError{fmt.Sprintf("unknown review edit %q", c.Op)}
	}
	return nil
}

func checkReviewRule(rule, effect string, points int) error {
	if !slices.Contains(ReviewRuleNames, rule) {
		return ValidationError{fmt.Sprintf("unknown rule %q", rule)}
	}
	if effect != "" && !slices.Contains(ReviewEffects, effect) {
		return ValidationError{fmt.Sprintf("unknown effect %q", effect)}
	}
	if points > 0 || points < MinReviewPoints {
		return ValidationError{fmt.Sprintf("points must be between %d and 0", MinReviewPoints)}
	}
	return nil
}
