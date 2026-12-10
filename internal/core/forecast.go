package core

import (
	"fmt"
	"math"
	"time"
)

type ForecastKind int

const (
	ForecastTooEarly ForecastKind = iota
	ForecastLikely
	ForecastEnough
	ForecastFull
)

func (k ForecastKind) String() string {
	switch k {
	case ForecastLikely:
		return "likely full"
	case ForecastEnough:
		return "likely enough"
	case ForecastFull:
		return "full"
	}
	return "too early"
}

const ForecastWeekHours = 7 * 24

type ForecastWeek [ForecastWeekHours]float64

type ForecastInput struct {
	Now           time.Time
	ResetsAt      time.Time
	Length        time.Duration
	Used          float64
	WeeksRecorded int
	Past          []ForecastWeek
}

type Forecast struct {
	Kind                     ForecastKind
	FullAt, Earliest, Latest time.Time
	AtReset, Low, High       float64
}

const (
	forecastWeeks                      = 4
	forecastMinWeeks                   = 2
	forecastFirstDay                   = 24 * time.Hour
	forecastSlow, forecastFast         = 0.6, 1.5
	forecastRoundsFull                 = 99.5
	forecastCarryMin, forecastCarryMax = 1.0 / 3, 3.0
	forecastJustLasts                  = 2 * time.Hour
)

func ForecastOf(in ForecastInput) Forecast {
	if in.Used >= 100 {
		return Forecast{Kind: ForecastFull}
	}
	passed := in.Length - in.ResetsAt.Sub(in.Now)
	if in.Length <= 0 || !in.ResetsAt.After(in.Now) || passed <= 0 || in.Used <= 0 || math.IsNaN(in.Used) {
		return Forecast{Kind: ForecastTooEarly}
	}
	if passed < forecastFirstDay {
		return Forecast{Kind: ForecastTooEarly}
	}
	past := in.pastWeeks()

	first, ahead := hoursAhead(passed, in.Length)
	t := float64(passed) / float64(in.Length)
	even := in.Used / t
	toCome := even - in.Used
	total, low, high := even, in.Used+forecastSlow*toCome, in.Used+forecastFast*toCome
	weights := ahead
	if len(past) > 0 {
		usual, after := usualRest(past, first, ahead)
		rest, usualSum := 0.0, 0.0
		low, high = even, even
		for w, a := range after {
			r := pastRest(past[w], in.Used, a, even)
			rest += r / float64(len(after))
			low, high = min(low, r), max(high, r)
		}
		total = rest
		for _, u := range usual {
			usualSum += u
		}
		if usualSum > 0 {
			weights = usual
		}
	}
	total = min(max(total, low), high)
	if total >= forecastRoundsFull {
		total, high = max(total, 100), max(high, 100)
	}

	if total < 100 {
		return Forecast{Kind: ForecastEnough, AtReset: total, Low: low, High: min(high, 100)}
	}
	spread := forecastSpread{start: in.ResetsAt.Add(-in.Length), now: in.Now, used: in.Used, first: first, weights: weights}
	return Forecast{Kind: ForecastLikely, FullAt: spread.fullAt(total), Earliest: spread.fullAt(high), Latest: spread.fullAt(low)}
}

func pastRest(week ForecastWeek, used, after, even float64) float64 {
	total := 0.0
	for _, g := range week {
		total += max(g, 0)
	}
	soFar := total - after
	k := forecastCarryMax
	switch {
	case soFar >= forecastRoundsFull:
		return max(even, 100)
	case total >= forecastRoundsFull:
		k = (100 - used) / (100 - soFar)
	case soFar > 0:
		k = used / soFar
	}
	return used + min(max(k, forecastCarryMin), forecastCarryMax)*after
}

func (in ForecastInput) pastWeeks() []ForecastWeek {
	if in.WeeksRecorded < forecastMinWeeks || len(in.Past) < forecastMinWeeks || in.Length != ForecastWeekHours*time.Hour {
		return nil
	}
	return in.Past[max(0, len(in.Past)-forecastWeeks):]
}

func hoursAhead(passed, length time.Duration) (first int, ahead []float64) {
	first = int(passed / time.Hour)
	for from := time.Duration(first) * time.Hour; from < length; from += time.Hour {
		to := min(from+time.Hour, length)
		ahead = append(ahead, (to - max(from, passed)).Hours())
	}
	return first, ahead
}

func usualRest(past []ForecastWeek, first int, ahead []float64) (usual, after []float64) {
	usual = make([]float64, len(ahead))
	after = make([]float64, len(past))
	for w, week := range past {
		for i, part := range ahead {
			gained := max(week[first+i], 0) * part
			usual[i] += gained / float64(len(past))
			after[w] += gained
		}
	}
	return usual, after
}

type forecastSpread struct {
	start, now time.Time
	used       float64
	first      int
	weights    []float64
}

func (s forecastSpread) fullAt(total float64) time.Time {
	if total < 100 {
		return time.Time{}
	}
	sum := 0.0
	for _, w := range s.weights {
		sum += w
	}
	hour, run := 0, 0.0
	for i, w := range s.weights {
		if w <= 0 {
			continue
		}
		hour = i
		run += w
		if s.used+(total-s.used)*run/sum >= 100 {
			break
		}
	}
	at := s.start.Add(time.Duration(s.first+hour) * time.Hour)
	if at.Before(s.now) {
		return s.now
	}
	return at
}

func ForecastWords(f Forecast, resetsAt time.Time, loc *time.Location) string {
	switch f.Kind {
	case ForecastLikely:
		likely := dayPart(f.FullAt, loc)
		words := "likely full " + likely
		if earliest := dayPart(f.Earliest, loc); earliest != likely {
			words += " · " + earliest + " at the earliest"
		}
		if f.Latest.IsZero() || resetsAt.Sub(f.Latest) <= forecastJustLasts {
			words += "; it may just last"
		}
		return words
	case ForecastEnough:
		about := min(math.Round(f.AtReset), 99)
		low, high := math.Round(f.Low), math.Round(f.High)
		if low == high {
			return fmt.Sprintf("likely enough: about %.0f%% when it resets", about)
		}
		return fmt.Sprintf("likely enough: about %.0f%% when it resets (%.0f to %.0f)", about, low, high)
	case ForecastFull:
		return "full"
	}
	return "too early to say"
}

func dayPart(at time.Time, loc *time.Location) string {
	if loc != nil {
		at = at.In(loc)
	}
	day, part := at.Weekday(), "evening"
	switch hour := at.Hour(); {
	case hour < 6:
		day, part = (day+6)%7, "night"
	case hour < 12:
		part = "morning"
	case hour < 18:
		part = "afternoon"
	}
	return day.String() + " " + part
}
