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

func WithMarks(scores map[string]Score, marks map[string]Mark, by string) map[string]Score {
	if len(marks) == 0 {
		return scores
	}
	out := maps.Clone(scores)
	if out == nil {
		out = map[string]Score{}
	}
	for p, m := range marks {
		pts := m.Level.Points()
		if pts == 0 {
			continue
		}
		sc, ok := out[p]
		if !ok {
			sc = Score{Kind: KindOf(p), Tier: TierLow}
		}
		was := sc.Tier
		if sc.Fold != "" {
			sc.Fold, sc.Why, was = "", "", TierLow
		}
		sc.Mark = m
		sc.Points += pts
		sc.Reasons = append([]Reason{{Points: pts, Text: by + ", " + string(m.Level) + ": " + m.Why}}, sc.Reasons...)
		sc.Tier = min(was, tierOfPoints(sc.Points))
		out[p] = sc
	}
	return out
}

func tierOfPoints(points int) Tier {
	switch {
	case points >= 6:
		return TierFirst
	case points >= 2:
		return TierNormal
	}
	return TierLow
}
