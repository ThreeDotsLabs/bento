package core

import (
	"strings"
	"time"
)

type UsageSplit struct {
	Start, End time.Time
	First      time.Time
	Before     float64
	Hours      []UsageSplitHour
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
	last, read := 0.0, false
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
			case r.Kind == UsageReadingRow && sameLimitKey(r.LimitKey, limitKey) && absDuration(r.ResetsAt.Sub(end)) <= usageSplitSlack:
				reading, has = r.Percent, true
				if r.Sources {
					nobody = UsageSourceElsewhere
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
			h.Parts = splitGrowth(growth, pending, nobody)
			pending = pending[:0]
		}
		last, read = max(last, reading), true
		out.Hours = append(out.Hours, h)
	}
	return out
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
