package core

import (
	"slices"
	"time"
)

type usageOutlookKey struct {
	account ID
	limit   string
}

type usageOutlook struct {
	resetsAt time.Time
	past     []ForecastWeek
	recorded int
	first    time.Time
	forecast Forecast
}

func (l UsageLimit) weekLong() bool {
	return l.Kind == "weekly_all" || l.Kind == "weekly_scoped"
}

func (s *State) UsageForecast(account ID, limitKey string) (Forecast, bool) {
	o, ok := s.UsageRecord.outlooks[usageOutlookKey{account, limitKey}]
	return o.forecast, ok
}

func (s *State) forecastUsage(at time.Time) {
	for id, m := range s.AccountUsage {
		s.UsageRecord.forecast(id, m.Limits, at)
	}
}

func (r *UsageRecord) forecast(account ID, limits []UsageLimit, at time.Time) {
	for _, lim := range limits {
		key := usageOutlookKey{account, lim.Key()}
		if !lim.weekLong() || lim.ResetsAt.IsZero() {
			delete(r.outlooks, key)
			continue
		}
		o, ok := r.outlooks[key]
		if !ok || o.first.IsZero() || !sameCycle(o.resetsAt, lim.ResetsAt) {
			o = r.outlookOf(account, lim)
		}
		o.forecast = ForecastOf(ForecastInput{Now: at, ResetsAt: lim.ResetsAt, Length: lim.Length(), Used: lim.Percent, WeeksRecorded: o.recorded, Past: o.past})
		if o.forecast.Kind != ForecastFull && (o.first.IsZero() || !o.first.Before(UsageHourOf(at))) {
			o.forecast = Forecast{Kind: ForecastTooEarly}
		}
		if r.outlooks == nil {
			r.outlooks = map[usageOutlookKey]usageOutlook{}
		}
		r.outlooks[key] = o
	}
}

func (r *UsageRecord) outlookOf(account ID, lim UsageLimit) usageOutlook {
	o := usageOutlook{resetsAt: lim.ResetsAt}
	start := lim.ResetsAt.Add(-lim.Length())
	type window struct {
		resetsAt time.Time
		readings []UsageRecordRow
	}
	var before []window
	take := func(row UsageRecordRow) {
		if row.Kind != UsageReadingRow || row.Account != string(account) || !sameLimitKey(row.LimitKey, lim.Key()) || row.ResetsAt.IsZero() {
			return
		}
		if sameCycle(row.ResetsAt, lim.ResetsAt) {
			if o.first.IsZero() || row.At.Before(o.first) {
				o.first = row.At
			}
			return
		}
		if row.ResetsAt.After(start.Add(time.Minute)) {
			return
		}
		i := slices.IndexFunc(before, func(w window) bool { return sameCycle(w.resetsAt, row.ResetsAt) })
		if i < 0 {
			before = append(before, window{resetsAt: row.ResetsAt})
			i = len(before) - 1
		}
		before[i].readings = append(before[i].readings, row)
	}
	for _, row := range r.rows {
		take(row)
	}
	for _, row := range r.Open.Rows {
		take(row)
	}
	slices.SortFunc(before, func(x, y window) int { return x.resetsAt.Compare(y.resetsAt) })
	for _, w := range before {
		if week, ok := recordedWeek(w.readings, w.resetsAt, lim.Length()); ok {
			o.past = append(o.past, week)
		}
	}
	o.recorded = len(o.past)
	o.past = o.past[max(0, len(o.past)-forecastWeeks):]
	return o
}

func sameLimitKey(a, b string) bool {
	canon := func(k string) string {
		if k == "weekly_scoped:"+fableWeek {
			return "weekly_scoped"
		}
		return k
	}
	return canon(a) == canon(b)
}

const usageRecordDropSlack = 2

func recordedWeek(readings []UsageRecordRow, resetsAt time.Time, length time.Duration) (ForecastWeek, bool) {
	var week ForecastWeek
	if len(readings) == 0 {
		return week, false
	}
	slices.SortStableFunc(readings, func(x, y UsageRecordRow) int { return x.At.Compare(y.At) })
	start := resetsAt.Add(-length)
	into := func(row UsageRecordRow) time.Duration { return row.At.Add(30 * time.Minute).Sub(start) }
	if into(readings[0]) >= 24*time.Hour || into(readings[len(readings)-1]) < length-24*time.Hour {
		return week, false
	}
	used := 0.0
	for _, row := range readings {
		if row.Percent < used-usageRecordDropSlack {
			return week, false
		}
		if row.Percent <= used {
			continue
		}
		hour := min(max(int(into(row)/time.Hour), 0), ForecastWeekHours-1)
		week[hour] += row.Percent - used
		used = row.Percent
	}
	return week, true
}
