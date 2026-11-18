package core

import (
	"slices"
	"time"
)

const UsageRecordKeep = 8 * 7 * 24 * time.Hour

type UsageRecord struct {
	Open UsageOpenHour `json:"open,omitzero"`

	rows     []UsageRecordRow
	loaded   bool
	skipped  int
	missing  UsageRecordMissing
	outlooks map[usageOutlookKey]usageOutlook
}

type UsageOpenHour struct {
	Hour time.Time        `json:"hour,omitzero"`
	Rows []UsageRecordRow `json:"rows,omitempty"`
}

func (r UsageRecord) IsZero() bool {
	return r.Open.Hour.IsZero() && len(r.Open.Rows) == 0
}

type UsageRecordMissing struct {
	Since time.Time
	Path  string
	Why   string
}

type LoadUsageRecord struct {
	Rows    []UsageRecordRow
	Skipped int
	Path    string
	Err     string
}

type UsageRecordFailed struct {
	Path string
	Why  string
}

type UsageRecordWorks struct{}

type UsageRecorded struct{ Rows []UsageRecordRow }

type UsageRecordChanged struct{}

func (LoadUsageRecord) isCommand()   {}
func (UsageRecordFailed) isCommand() {}
func (UsageRecordWorks) isCommand()  {}
func (UsageRecorded) isEvent()       {}
func (UsageRecordChanged) isEvent()  {}

func (a *applier) applyUsageRecord(cmd Command) error {
	r := &a.s.UsageRecord
	switch c := cmd.(type) {
	case LoadUsageRecord:
		if c.Err != "" {
			r.fail(c.Path, c.Err, a.now)
			a.emit(UsageRecordChanged{})
			return nil
		}
		rows := make([]UsageRecordRow, 0, len(c.Rows)+len(r.rows))
		rows = append(rows, c.Rows...)
		if !r.loaded {
			rows = append(rows, r.rows...)
		}
		r.rows = nil
		r.keep(rows, a.now)
		r.loaded, r.skipped, r.missing = true, c.Skipped, UsageRecordMissing{}
		r.outlooks = nil
		a.s.forecastUsage(a.now)
		a.emit(UsageRecordChanged{})
		return nil
	case UsageRecordFailed:
		r.fail(c.Path, c.Why, a.now)
		a.emit(UsageRecordChanged{})
		return nil
	case UsageRecordWorks:
		if r.missing == (UsageRecordMissing{}) {
			return nil
		}
		r.missing = UsageRecordMissing{}
		a.emit(UsageRecordChanged{})
		return nil
	}
	return ErrUnknownCommand
}

func (r *UsageRecord) fail(path, why string, now time.Time) {
	since := r.missing.Since
	if since.IsZero() {
		since = now
	}
	r.missing = UsageRecordMissing{Since: since, Path: path, Why: why}
}

func (r *UsageRecord) keep(rows []UsageRecordRow, now time.Time) {
	if len(r.rows) == 0 {
		r.rows = rows
	} else {
		r.rows = append(r.rows, rows...)
	}
	byHour := func(x, y UsageRecordRow) int { return x.When().Compare(y.When()) }
	if !slices.IsSortedFunc(r.rows, byHour) {
		slices.SortStableFunc(r.rows, byHour)
	}
	oldest := UsageHourOf(now.Add(-UsageRecordKeep))
	old, _ := slices.BinarySearchFunc(r.rows, oldest, func(row UsageRecordRow, t time.Time) int { return row.When().Compare(t) })
	r.rows = r.rows[old:]
}

func (a *applier) closeUsageHours(at time.Time) {
	r := &a.s.UsageRecord
	hour := UsageHourOf(at)
	if !hour.After(r.Open.Hour) {
		return
	}
	rows := r.Open.Rows
	r.Open = UsageOpenHour{Hour: hour}
	if len(rows) > 0 {
		r.keep(slices.Clone(rows), at)
		a.emit(UsageRecorded{Rows: rows})
	}
	a.s.forecastUsage(at)
}

func (a *applier) recordUsageTokens(c CountAgentTokens, ag *Agent, weight float64) {
	at := c.At
	if at.IsZero() {
		at = a.now
	}
	a.closeUsageHours(at)
	r := &a.s.UsageRecord
	add := UsageRecordRow{Kind: UsageAgentRow, Account: string(c.AccountID), Hour: r.Open.Hour, Model: c.Model}
	if ag != nil {
		add.Agent, add.Worktree, add.Space, add.Title = string(ag.ID), string(ag.WorktreeID), string(ag.SpaceID), a.s.agentTitle(ag)
	}
	i := slices.IndexFunc(r.Open.Rows, func(x UsageRecordRow) bool {
		return x.Kind == UsageAgentRow && x.Account == add.Account && x.Agent == add.Agent && x.Model == add.Model
	})
	if i < 0 {
		r.Open.Rows = append(r.Open.Rows, add)
		i = len(r.Open.Rows) - 1
	}
	row := &r.Open.Rows[i]
	row.Worktree, row.Space, row.Title = add.Worktree, add.Space, add.Title
	row.Units += weight
	row.Input += c.Tokens.Input
	row.Output += c.Tokens.Output
	row.CacheRead += c.Tokens.CacheRead
	row.CacheWrite += c.Tokens.CacheWrite
}

func (a *applier) usageRead(account ID, prev, cur []UsageLimit, at time.Time) {
	a.recordUsageReading(account, prev, cur, at)
	a.s.UsageRecord.forecast(account, cur, at)
	a.alertUsage(account, cur, at)
}

func (a *applier) accountUsageRead(c ReportAccountUsage, prev, cur []UsageLimit, at time.Time) {
	if len(c.Limits) > 0 {
		a.usageRead(c.AccountID, prev, cur, at)
	}
}

func (a *applier) recordUsageReading(account ID, prev, cur []UsageLimit, at time.Time) {
	a.closeUsageHours(at)
	r := &a.s.UsageRecord
	for _, lim := range cur {
		before, had := limitOf(prev, lim.Key())
		if had && windowMove(before.ResetsAt, lim.ResetsAt, at) == windowNext {
			r.keepLastReading(account, before)
		}
		i := r.openReading(account, lim, r.Open.Hour)
		r.Open.Rows[i].Percent, r.Open.Rows[i].ResetsAt = lim.Percent, lim.ResetsAt
	}
}

func (r *UsageRecord) keepLastReading(account ID, last UsageLimit) {
	if last.ResetsAt.IsZero() {
		return
	}
	hour := UsageHourOf(last.ResetsAt.Add(-time.Nanosecond))
	if hour.After(r.Open.Hour) {
		hour = r.Open.Hour
	}
	for i := len(r.rows) - 1; i >= 0 && !r.rows[i].When().Before(hour); i-- {
		if r.rows[i].readingOf(account, last, hour) {
			return
		}
	}
	i := r.openReading(account, last, hour)
	r.Open.Rows[i].Percent = last.Percent
}

func (r *UsageRecord) openReading(account ID, lim UsageLimit, hour time.Time) int {
	if i := slices.IndexFunc(r.Open.Rows, func(x UsageRecordRow) bool { return x.readingOf(account, lim, hour) }); i >= 0 {
		return i
	}
	r.Open.Rows = append(r.Open.Rows, UsageRecordRow{Kind: UsageReadingRow, Account: string(account), At: hour, LimitKey: lim.Key(), Percent: lim.Percent, ResetsAt: lim.ResetsAt})
	return len(r.Open.Rows) - 1
}

func (row UsageRecordRow) readingOf(account ID, lim UsageLimit, hour time.Time) bool {
	return row.Kind == UsageReadingRow && row.Account == string(account) && row.LimitKey == lim.Key() &&
		row.At.Equal(hour) && sameCycle(row.ResetsAt, lim.ResetsAt)
}

func (s *State) UsageRecordStarts() (time.Time, bool) {
	r := &s.UsageRecord
	var first time.Time
	if len(r.rows) > 0 {
		first = r.rows[0].When()
	}
	for _, row := range r.Open.Rows {
		if first.IsZero() || row.When().Before(first) {
			first = row.When()
		}
	}
	return first, !first.IsZero()
}

func (s *State) UsageHours(account ID, from, to time.Time) []UsageRecordRow {
	r := &s.UsageRecord
	from = UsageHourOf(from)
	in := func(row UsageRecordRow) bool {
		return row.Account == string(account) && !row.When().Before(from) && row.When().Before(to)
	}
	var out []UsageRecordRow
	first, _ := slices.BinarySearchFunc(r.rows, from, func(row UsageRecordRow, t time.Time) int { return row.When().Compare(t) })
	for _, row := range r.rows[first:] {
		if !row.When().Before(to) {
			break
		}
		if in(row) {
			out = append(out, row)
		}
	}
	sorted := true
	for _, row := range r.Open.Rows {
		if in(row) {
			sorted = sorted && (len(out) == 0 || !row.When().Before(out[len(out)-1].When()))
			out = append(out, row)
		}
	}
	if !sorted {
		slices.SortStableFunc(out, func(x, y UsageRecordRow) int { return x.When().Compare(y.When()) })
	}
	return out
}

func (s *State) UsageRecordMissing() (UsageRecordMissing, bool) {
	m := s.UsageRecord.missing
	return m, !m.Since.IsZero()
}

func (s *State) UsageRecordSkipped() int { return s.UsageRecord.skipped }
