package review

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

type Rule string

const (
	RuleIdentical  Rule = "identical"
	RuleGenerated  Rule = "generated"
	RuleLock       Rule = "lock"
	RuleVendored   Rule = "vendored"
	RuleMoved      Rule = "moved"
	RuleSymlink    Rule = "symlinks"
	RuleBinary     Rule = "binary"
	RuleFixture    Rule = "fixtures"
	RuleWhitespace Rule = "whitespace"
	RuleDeleted    Rule = "deleted"
)

var Rules = []Rule{RuleIdentical, RuleGenerated, RuleLock, RuleVendored, RuleMoved, RuleSymlink, RuleBinary, RuleFixture, RuleWhitespace, RuleDeleted}

func (r Rule) Label() string {
	switch r {
	case RuleIdentical:
		return "Identical changes"
	case RuleGenerated:
		return "Generated"
	case RuleLock:
		return "Lock files"
	case RuleVendored:
		return "Vendored"
	case RuleMoved:
		return "Moved, unchanged"
	case RuleSymlink:
		return "Symlinks"
	case RuleBinary:
		return "Binary files"
	case RuleFixture:
		return "Fixtures and snapshots"
	case RuleWhitespace:
		return "Whitespace only"
	case RuleDeleted:
		return "Deleted files"
	}
	return string(r)
}

func (r Rule) Tag() string {
	switch r {
	case RuleLock:
		return "lock"
	case RuleSymlink:
		return "symlink"
	case RuleFixture:
		return "snapshot"
	}
	return string(r)
}

func (r Rule) Matches() string {
	switch r {
	case RuleIdentical:
		return "the same change as in an earlier file, line numbers aside"
	case RuleGenerated:
		return "a generated pattern, or a \"Code generated … DO NOT EDIT\" header"
	case RuleLock:
		return "go.sum, package-lock.json, yarn.lock, uv.lock and others"
	case RuleVendored:
		return "vendor/, node_modules/, dist/, build/, or linguist-vendored"
	case RuleMoved:
		return "renamed with no changed line, or only its permissions changed"
	case RuleSymlink:
		return "links to other files"
	case RuleBinary:
		return "files git can't show as text"
	case RuleFixture:
		return "testdata/, __snapshots__/, *.golden, and the space's fixtures"
	case RuleWhitespace:
		return "no line is left when whitespace is ignored"
	case RuleDeleted:
		return "the whole file is gone"
	}
	return ""
}

func (r Rule) reason() string {
	switch r {
	case RuleGenerated:
		return "generated"
	case RuleLock:
		return "lock file"
	case RuleVendored:
		return "vendored"
	case RuleMoved:
		return "moved, unchanged"
	case RuleSymlink:
		return "symbolic link"
	case RuleBinary:
		return "binary file"
	case RuleFixture:
		return "test fixture or snapshot"
	case RuleWhitespace:
		return "only whitespace changed"
	case RuleDeleted:
		return "deleted file"
	}
	return string(r)
}

type Effect string

const (
	EffectFold  Effect = "fold"
	EffectLower Effect = "lower"
	EffectOff   Effect = "off"
)

var Effects = []Effect{EffectFold, EffectLower, EffectOff}

const MinPoints = -20

type RuleSetting struct {
	Effect Effect
	Points int
}

func DefaultRule(r Rule) RuleSetting {
	switch r {
	case RuleFixture, RuleWhitespace:
		return RuleSetting{Effect: EffectLower, Points: -3}
	case RuleDeleted:
		return RuleSetting{Effect: EffectLower, Points: -2}
	}
	return RuleSetting{Effect: EffectFold}
}

func LowerPoints(r Rule) int { return defaultPoints(r) }

func defaultPoints(r Rule) int {
	if p := DefaultRule(r).Points; p != 0 {
		return p
	}
	return -3
}

type Signal string

const (
	SignalSize    Signal = "size"
	SignalChurn   Signal = "churn"
	SignalAuthors Signal = "authors"
	SignalAge     Signal = "age"
	SignalKind    Signal = "kind"
)

var Signals = []Signal{SignalSize, SignalChurn, SignalAuthors, SignalAge, SignalKind}

func (s Signal) Label() string {
	switch s {
	case SignalSize:
		return "Size within the change (top 20% +3, next 30% +1)"
	case SignalChurn:
		return "Churn in the last year (2 commits +1 … 11 or more +4)"
	case SignalAuthors:
		return "Number of authors (2 +1, 3 or more +2)"
	case SignalAge:
		return "Old code changed again (untouched for 180 days +2, new file +1)"
	case SignalKind:
		return "Kind of file (content people read +2, source and docs +1)"
	}
	return string(s)
}

func (s Signal) Points() string {
	switch s {
	case SignalSize:
		return "3 points for the largest fifth of the change, 1 for the next 30%"
	case SignalChurn:
		return "From 1 point for 2 commits to 4 for 11 or more"
	case SignalAuthors:
		return "1 point for 2 authors, 2 for 3 or more"
	case SignalAge:
		return "2 points when nobody touched it for 180 days, 1 for a new file"
	case SignalKind:
		return "2 points for content people read, 1 for source and docs"
	}
	return ""
}

type Config struct {
	Rules      map[Rule]RuleSetting
	SignalsOff map[Signal]bool
}

func (c Config) Rule(r Rule) RuleSetting {
	set, ok := c.Rules[r]
	if !ok || set.Effect == "" {
		return DefaultRule(r)
	}
	if set.Effect != EffectLower {
		return RuleSetting{Effect: set.Effect}
	}
	if set.Points >= 0 {
		set.Points = defaultPoints(r)
	}
	return set
}

func (c Config) Signal(s Signal) bool { return !c.SignalsOff[s] }

type Verdict struct {
	Rule   Rule
	Effect Effect
	Points int
	Why    string
	Always string
}

func Explain(set PatternSet, cfg Config, p, header string, symlink bool) Verdict {
	in := Input{File: gitdiff.File{Path: p}, Header: header}
	in.Pattern, _ = set.Match(p)
	if in.Pattern.Is == IsAlways {
		return Verdict{Always: in.Pattern.String()}
	}
	if symlink {
		in.File.NewMode = gitdiff.ModeSymlink
	}
	for _, r := range []Rule{RuleGenerated, RuleLock, RuleVendored, RuleSymlink, RuleFixture} {
		why, ok := ruleMatch(r, in)
		if !ok {
			continue
		}
		set := cfg.Rule(r)
		if set.Effect == EffectOff {
			continue
		}
		return Verdict{Rule: r, Effect: set.Effect, Points: set.Points, Why: why}
	}
	return Verdict{}
}

type Folder string

const (
	ByDetection Folder = "detection"
	ByYourRule  Folder = "rule"
)

func (s Score) FoldedBy() (by Folder, glob, how string) {
	why := s.Why
	if rest, ok := strings.CutPrefix(why, "header "); ok {
		return ByDetection, "", "header: " + rest
	}
	rest, ok := strings.CutPrefix(why, "pattern ")
	if !ok {
		return ByDetection, "", why
	}
	open := strings.LastIndex(rest, " (")
	if open < 0 || !strings.HasSuffix(rest, ")") {
		return ByDetection, "", why
	}
	glob, from := rest[:open], rest[open+2:len(rest)-1]
	switch Source(from) {
	case FromProject, FromLocal:
		return ByYourRule, glob, "your rule: " + glob
	case FromBuiltin:
		switch s.Fold {
		case RuleVendored:
			return ByDetection, glob, "a vendored folder: " + glob
		case RuleLock:
			return ByDetection, glob, "a lock file"
		case RuleFixture:
			return ByDetection, glob, "a fixture: " + glob
		}
		return ByDetection, glob, "a generator's name: " + glob
	}
	attr := "linguist-generated"
	if s.Fold == RuleVendored {
		attr = "linguist-vendored"
	}
	return ByDetection, glob, from + ": " + attr
}
