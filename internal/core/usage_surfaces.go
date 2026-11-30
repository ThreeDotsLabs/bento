package core

import (
	"math"
	"time"
)

var surfaceSources = []UsageSource{UsageSourceChat, UsageSourceCowork, UsageSourceOtherApps}

type usageSurfaces struct {
	rows []UsageRow
	week UsageLimit
	at   time.Time
	came bool
}

func (m AccountMeter) surfaces() usageSurfaces {
	return usageSurfaces{rows: m.Breakdown, week: m.BreakdownWeek, at: m.BreakdownAt}
}

func (sp usageSurfaces) percents(lim UsageLimit) map[string]float64 {
	if lim.Kind != "weekly_all" || len(sp.rows) == 0 || sp.week.Kind != lim.Kind || !sameCycle(sp.week.ResetsAt, lim.ResetsAt) {
		return nil
	}
	out := make(map[string]float64, len(sp.rows))
	for _, r := range sp.rows {
		out[r.Key] += sp.week.Percent * r.Percent / 100
	}
	return out
}

func (sp usageSurfaces) of(lim UsageLimit) map[UsageSource]float64 {
	return surfaceTargets(sp.percents(lim))
}

func surfaceTargets(percents map[string]float64) map[UsageSource]float64 {
	if percents == nil {
		return nil
	}
	out := make(map[UsageSource]float64, len(surfaceSources))
	for key, p := range percents {
		if src, ok := UsageSourceOfSurface(key); ok {
			out[src] += p
		}
	}
	return out
}

func (u *Usage) sourceShare(account ID, lim UsageLimit, src UsageSource) float64 {
	var sum float64
	for _, sh := range u.Shares {
		if sh.AgentID == "" && sh.Source == src && sh.Account() == account && sh.Limit == lim.Key() && sameCycle(sh.ResetsAt, lim.ResetsAt) {
			sum += sh.Percent
		}
	}
	return sum
}

func (u *Usage) takeSurfaces(account ID, lim UsageLimit, targets map[UsageSource]float64, growth float64) float64 {
	want := make([]float64, len(surfaceSources))
	var total float64
	for i, src := range surfaceSources {
		want[i] = max(targets[src]-u.sourceShare(account, lim, src), 0)
		total += want[i]
	}
	if total <= 0 || growth <= 0 {
		return 0
	}
	take := min(growth, total)
	for i, src := range surfaceSources {
		if want[i] > 0 {
			u.addShare(UsageShare{AccountID: account, Limit: lim.Key(), ResetsAt: lim.ResetsAt, Source: src, Percent: take * want[i] / total})
		}
	}
	return take
}

func (u *Usage) firstSplit(account ID, limits []UsageLimit, was, split usageSurfaces) bool {
	lim, ok := limitOf(limits, "weekly_all")
	if !split.came || !ok || split.of(lim) == nil || was.of(lim) != nil {
		return false
	}
	for _, src := range surfaceSources {
		if u.sourceShare(account, lim, src) > 0 {
			return false
		}
	}
	return true
}

func (u *Usage) placeFirstSplit(account ID, limits []UsageLimit, split usageSurfaces) {
	lim, ok := limitOf(limits, "weekly_all")
	if !ok {
		return
	}
	targets := split.of(lim)
	need := make([]float64, len(surfaceSources))
	var sum float64
	for i, src := range surfaceSources {
		need[i] = max(targets[src]-u.sourceShare(account, lim, src), 0)
		sum += need[i]
	}
	nobody := []UsageSource{UsageSourceUntold, UsageSourceElsewhere, ""}
	var pool float64
	for _, src := range nobody {
		pool += u.sourceShare(account, lim, src)
	}
	if sum <= 0 || pool <= 0 {
		return
	}
	fit := min(1, pool/sum)
	for i, src := range surfaceSources {
		want := need[i] * fit
		to := UsageShare{AccountID: account, Limit: lim.Key(), ResetsAt: lim.ResetsAt, Source: src}
		for _, from := range nobody {
			want -= u.moveShare(account, lim, from, to, want)
		}
	}
}

func (u *Usage) splitGone(account ID, limits []UsageLimit) {
	lim, ok := limitOf(limits, "weekly_all")
	if !ok {
		return
	}
	u.moveShare(account, lim, UsageSourceUntold, UsageShare{AccountID: account, Limit: lim.Key(), ResetsAt: lim.ResetsAt, Source: UsageSourceElsewhere}, math.Inf(1))
}

func (u *Usage) fitSurfaces(s *State, account ID, limits []UsageLimit, split usageSurfaces) {
	lim, ok := limitOf(limits, "weekly_all")
	if !ok {
		return
	}
	targets := split.of(lim)
	if targets == nil {
		return
	}
	of := func(sh UsageShare) bool {
		return sh.Account() == account && sh.Limit == lim.Key() && sameCycle(sh.ResetsAt, lim.ResetsAt)
	}
	for _, src := range surfaceSources {
		need := targets[src] - u.sourceShare(account, lim, src)
		if need <= 0 {
			continue
		}
		to := UsageShare{AccountID: account, Limit: lim.Key(), ResetsAt: lim.ResetsAt, Source: src}
		for _, from := range []UsageSource{UsageSourceUntold, UsageSourceElsewhere, ""} {
			need -= u.moveShare(account, lim, from, to, need)
		}
		if need <= 0 {
			continue
		}
		var pool float64
		for _, sh := range u.Shares {
			if of(sh) && !sh.Source.Surface() {
				pool += sh.Percent
			}
		}
		if pool <= 0 {
			continue
		}
		moved := min(need, pool)
		for i := range u.Shares {
			if sh := &u.Shares[i]; of(*sh) && !sh.Source.Surface() {
				gave := sh.Percent * moved / pool
				sh.Percent -= gave
				s.agentGaveBack(account, lim, sh.AgentID, gave)
			}
		}
		to.Percent = moved
		u.addShare(to)
	}
	u.moveShare(account, lim, UsageSourceUntold, UsageShare{AccountID: account, Limit: lim.Key(), ResetsAt: lim.ResetsAt, Source: UsageSourceElsewhere}, math.Inf(1))
}
