package core

import (
	"math"
	"strconv"
	"strings"
	"time"
)

func usedPercent(p float64) string {
	if p >= 20 {
		return wholePercent(p)
	}
	tenths := math.Floor(p*10 + 1e-6)
	return strings.TrimSuffix(strconv.FormatFloat(tenths/10, 'f', 1, 64), ".0") + "%"
}

func wholePercent(p float64) string {
	return strconv.Itoa(int(math.Floor(p+1e-6))) + "%"
}

func usageClock(at, now time.Time) string {
	l := at.In(now.Location())
	day := func(t time.Time) time.Time {
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	}
	switch days := int(math.Round(day(l).Sub(day(now)).Hours() / 24)); days {
	case 0:
		return l.Format("15:04")
	case -1:
		return "yesterday " + l.Format("15:04")
	case 1:
		return "tomorrow " + l.Format("15:04")
	}
	return l.Format("Mon 15:04")
}

func weekWords(limitKey string) string {
	if scope := scopeOfKey(limitKey); scope != "" {
		return "this week's " + scope + " limit"
	}
	return "this week's limit"
}

func (s *State) weekWordsOn(account ID, limitKey string) string {
	if scopeOfKey(limitKey) == "" && s.weeksOn(account) > 1 {
		return "this week's all-models limit"
	}
	return weekWords(limitKey)
}

func (s *State) weeksOn(account ID) int {
	n := 0
	for _, l := range s.AccountMeter(account).Limits {
		if l.Weekly() {
			n++
		}
	}
	return n
}

func periodWords(p BudgetPeriod) string {
	if p == BudgetInTotal {
		return "in total"
	}
	return "this week"
}

func (s *State) periodWordsOn(account ID, p BudgetPeriod, limitKey string) string {
	if p == BudgetInTotal || s.weeksOn(account) < 2 {
		return periodWords(p)
	}
	return "of " + s.weekWordsOn(account, limitKey)
}

func scopeOfKey(limitKey string) string {
	kind, scope, _ := strings.Cut(limitKey, ":")
	return UsageLimit{Kind: kind, Scope: scope}.ScopeName()
}

func (s *State) likelyFull(account ID, lim UsageLimit, now time.Time) (string, bool) {
	f, ok := s.UsageForecast(account, lim.Key())
	if !ok || f.Kind != ForecastLikely {
		return "", false
	}
	name := "the weekly limit"
	if scope := lim.ScopeName(); scope != "" {
		name = "the " + scope + " limit"
	}
	return name + " is likely full " + dayWord(f.FullAt, now), true
}

func dayWord(at, now time.Time) string {
	l := at.In(now.Location())
	y, m, d := now.Date()
	switch day := time.Date(y, m, d, 0, 0, 0, 0, now.Location()); {
	case l.Before(day.AddDate(0, 0, 1)):
		return "today"
	case l.Before(day.AddDate(0, 0, 2)):
		return "tomorrow"
	}
	return l.Weekday().String()
}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func (s *State) agentPlace(ag *Agent) string {
	sp, wt := s.worktree(ag.WorktreeID)
	if sp == nil || wt == nil {
		return ""
	}
	return "in " + sp.Name + " · " + wt.DisplayName()
}

func (s *State) accountName(id ID) string {
	if acc, ok := s.Account(id); ok {
		return acc.Name
	}
	return string(id)
}
