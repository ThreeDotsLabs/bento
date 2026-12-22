package core

import "time"

func UsedPercent(p float64) string { return usedPercent(p) }

func WeekWords(lim UsageLimit) string { return weekWords(lim.Key()) }

func (s *State) WeekWordsOn(account ID, lim UsageLimit) string {
	return s.weekWordsOn(account, lim.Key())
}

func (s *State) PeriodWordsOn(account ID, p BudgetPeriod, lim UsageLimit) string {
	return s.periodWordsOn(account, p, lim.Key())
}

func (s *State) AccountName(id ID) string { return s.accountName(id) }

func UsageClock(at, now time.Time) string { return usageClock(at, now) }
