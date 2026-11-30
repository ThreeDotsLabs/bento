package core

import (
	"maps"
	"strings"
	"time"
)

type UsageSplit struct {
	Start, End     time.Time
	First          time.Time
	Before         float64
	BeforeSurfaces map[UsageSource]float64
	SplitAt        time.Time
	Hours          []UsageSplitHour
}

type UsageSplitHour struct {
	Hour    time.Time
	Reading float64
	Parts   []UsageSplitPart
}

type UsageSplitPart struct {
	Agent, Worktree, Space ID
	Title                  string
	Source                 UsageSource
	Program                AgentKind
	Percent                float64
}

func (p UsageSplitPart) Other() bool { return p.Agent == "" && p.Space == "" }

const usageSplitSlack = 2 * time.Hour

const usageWeek = 7 * 24 * time.Hour

func SplitUsageWeek(rows []UsageRecordRow, limitKey string, end time.Time) UsageSplit {
	kind, scope, _ := strings.Cut(limitKey, ":")
	lim := UsageLimit{Kind: kind, Scope: scope}
	out := UsageSplit{Start: end.Add(-usageWeek), End: end}
	first := UsageHourOf(out.Start)
	var pending []splitWaiting
	var surfaces splitSurfaces
	last, read := 0.0, false
	unexplained := 0.0
	for i := 0; i < len(rows); {
		hour := rows[i].When()
		j := i
		for j < len(rows) && rows[j].When().Equal(hour) {
			j++
		}
		if hour.Before(first) || !hour.Before(end) {
			i = j
			continue
		}
		reading, has := 0.0, false
		nobody := UsageSource("")
		var split map[string]float64
		for _, r := range rows[i:j] {
			switch {
			case r.Kind == UsageAgentRow && r.Units > 0 && lim.DrawnOnBy(r.Model):
				p := UsageSplitPart{Agent: ID(r.Agent), Worktree: ID(r.Worktree), Space: ID(r.Space), Title: r.Title, Source: r.Source, Program: r.Program}
				found := false
				for k := range pending {
					if w := pending[k].part; w.Agent == p.Agent && w.Worktree == p.Worktree && w.Space == p.Space && w.Source == p.Source && w.Program == p.Program {
						pending[k].units += r.Units
						if p.Title != "" {
							pending[k].part.Title = p.Title
						}
						found = true
						break
					}
				}
				if !found {
					pending = append(pending, splitWaiting{part: p, units: r.Units})
				}
			case r.Kind == UsageReadingRow && r.LimitKey == limitKey && absDuration(r.ResetsAt.Sub(end)) <= usageSplitSlack:
				reading, has, split = r.Percent, true, nil
				if r.Sources {
					nobody = UsageSourceElsewhere
				}
				if lim.Kind == "weekly_all" {
					split = r.Surfaces
				}
			}
		}
		i = j
		if !has {
			continue
		}
		h := UsageSplitHour{Hour: hour, Reading: reading}
		late := !read && hour.After(first)
		if late {
			out.First, out.Before = hour, reading
			pending = pending[:0]
			unexplained += reading
		}
		if targets := surfaceTargets(split); targets != nil {
			if surfaces.read(targets, !read && !late, unexplained) && late {
				out.BeforeSurfaces = maps.Clone(surfaces.given)
			}
			out.SplitAt = hour
		}
		growth, grew := 0.0, false
		switch {
		case late:
		case !read:
			out.First = hour
			growth, grew = reading, true
		case reading > last:
			growth, grew = reading-last, true
		}
		if grew {
			var rest float64
			h.Parts, rest = surfaces.take(growth)
			if rest > 0 || len(h.Parts) == 0 {
				h.Parts = append(h.Parts, splitGrowth(rest, pending, nobody)...)
				pending = pending[:0]
			}
			for _, p := range h.Parts {
				if p.Legacy() || p.Agent == "" && p.Source == UsageSourceElsewhere {
					unexplained += p.Percent
				}
			}
		}
		last, read = max(last, reading), true
		out.Hours = append(out.Hours, h)
	}
	return out
}

type splitSurfaces struct {
	targets, given map[UsageSource]float64
	seen           bool
}

func (ss *splitSurfaces) read(targets map[UsageSource]float64, fromStart bool, unexplained float64) bool {
	ss.targets = targets
	if ss.seen {
		return false
	}
	ss.seen = true
	ss.given = map[UsageSource]float64{}
	if fromStart {
		return true
	}
	var sum float64
	for _, p := range targets {
		sum += p
	}
	fit := 1.0
	if sum > unexplained {
		fit = unexplained / sum
	}
	for src, p := range targets {
		if p > 0 {
			ss.given[src] = p * fit
		}
	}
	return true
}

func (ss *splitSurfaces) take(growth float64) ([]UsageSplitPart, float64) {
	want := make([]float64, len(surfaceSources))
	var total float64
	for i, src := range surfaceSources {
		want[i] = max(ss.targets[src]-ss.given[src], 0)
		total += want[i]
	}
	if total <= 0 || growth <= 0 {
		return nil, growth
	}
	take := min(growth, total)
	var parts []UsageSplitPart
	for i, src := range surfaceSources {
		if want[i] > 0 {
			p := take * want[i] / total
			ss.given[src] += p
			parts = append(parts, UsageSplitPart{Source: src, Percent: p})
		}
	}
	return parts, growth - take
}

type splitWaiting struct {
	part  UsageSplitPart
	units float64
}

func splitGrowth(growth float64, pending []splitWaiting, nobody UsageSource) []UsageSplitPart {
	var total float64
	for _, w := range pending {
		total += w.units
	}
	if total == 0 {
		return []UsageSplitPart{{Source: nobody, Percent: growth}}
	}
	parts := make([]UsageSplitPart, 0, len(pending))
	for _, w := range pending {
		p := w.part
		p.Percent = growth * w.units / total
		parts = append(parts, p)
	}
	return parts
}

func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}
