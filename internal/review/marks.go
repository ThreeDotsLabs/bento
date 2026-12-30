package review

import "maps"

type MarkLevel string

const (
	MarkCritical MarkLevel = "critical"
	MarkCore     MarkLevel = "core"
	MarkNotable  MarkLevel = "notable"
)

var MarkLevels = []MarkLevel{MarkCritical, MarkCore, MarkNotable}

func (l MarkLevel) Points() int {
	switch l {
	case MarkCritical:
		return 6
	case MarkCore:
		return 4
	case MarkNotable:
		return 2
	}
	return 0
}

func (l MarkLevel) Known() bool { return l.Points() > 0 }

type Mark struct {
	Level MarkLevel
	Why   string
}

func (l MarkLevel) Rank() int {
	switch l {
	case MarkCritical:
		return 3
	case MarkCore:
		return 2
	case MarkNotable:
		return 1
	}
	return 0
}

func (l MarkLevel) Cells() int {
	if r := l.Rank(); r > 0 {
		return r + 2
	}
	return 0
}

func (s Score) Order() int {
	if r := s.Mark.Level.Rank(); r > 0 {
		return r * 1000
	}
	if s.Held != nil {
		return s.Held.Points
	}
	return s.Points
}

type Place struct {
	Points int
	Tier   Tier
}

func (s Score) ListTier() Tier {
	if s.Held != nil {
		return s.Held.Tier
	}
	return s.Tier
}

func HoldPlaces(old, now map[string]Score) map[string]Score {
	if len(old) == 0 {
		return now
	}
	out := make(map[string]Score, len(now))
	for p, s := range now {
		if o, ok := old[p]; ok && o.Fold == s.Fold && o.Always == s.Always && o.CopyOf == s.CopyOf {
			at := Place{Points: o.Points, Tier: o.ListTier()}
			if o.Held != nil {
				at = *o.Held
			}
			if at != (Place{Points: s.Points, Tier: s.Tier}) {
				s.Held = &at
			}
		}
		out[p] = s
	}
	return out
}

func NormalWords(by string) string {
	return by + " marked the files to read first, not this one: Normal, in bento's order"
}

func WithMarks(scores map[string]Score, marks map[string]Mark, by string) map[string]Score {
	known := false
	for _, m := range marks {
		known = known || m.Level.Known()
	}
	if !known {
		return scores
	}
	out := maps.Clone(scores)
	if out == nil {
		out = map[string]Score{}
	}
	for p, sc := range out {
		sc.RankedBy = by
		if sc.Fold == "" && sc.Tier != TierNoReview && sc.Always == "" {
			sc.Tier = TierNormal
		}
		out[p] = sc
	}
	for p, m := range marks {
		pts := m.Level.Points()
		if pts == 0 {
			continue
		}
		sc, ok := out[p]
		if !ok {
			sc = Score{Kind: KindOf(p), RankedBy: by}
		}
		if sc.Fold != "" {
			sc.Fold, sc.Why = "", ""
		}
		sc.Mark = m
		sc.Points += pts
		sc.Reasons = append([]Reason{{Points: pts, Text: by + ", " + string(m.Level) + ": " + m.Why}}, sc.Reasons...)
		sc.Tier = TierFirst
		out[p] = sc
	}
	return out
}
