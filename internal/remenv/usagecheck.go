package remenv

import (
	"errors"
	"math"
	"regexp"
	"slices"
	"time"
)

const MaxReportTokens = 50_000_000

const MaxReportCost = 1000

const MaxReportLimits = 16

const MaxTotalAnswers = 1_000_000

var reportModel = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/@\[\]-]{0,127}$`)

func CheckUsageReport(r UsageReport) error {
	most, mostCost := int64(MaxReportTokens), float64(MaxReportCost)
	if r.Answers > 0 {
		if r.Answers > MaxTotalAnswers || r.FailedAnswers > r.Answers {
			return errors.New("a total no day of an agent's answers makes")
		}
		if len(r.Limits) > 0 {
			return errors.New("a total reads no window")
		}
		most *= int64(r.Answers)
		mostCost *= float64(r.Answers)
	} else if r.FailedAnswers > 0 {
		return errors.New("failed answers outside a total")
	}
	for _, n := range []int64{r.Input, r.Output, r.CacheRead, r.CacheWrite} {
		if n < 0 || n > most {
			return errors.New("a count no model answer has")
		}
	}
	if math.IsNaN(r.Cost) || r.Cost < 0 || r.Cost > mostCost {
		return errors.New("a price no model answer has")
	}
	if r.Model != "" && !reportModel.MatchString(r.Model) {
		return errors.New("no model's name")
	}
	if len(r.Limits) > MaxReportLimits {
		return errors.New("more windows than a model answer reads")
	}
	for _, l := range r.Limits {
		if len(l.Kind) > 64 || len(l.Scope) > 64 {
			return errors.New("a window no provider reads")
		}
	}
	return nil
}

var windowKinds = []string{"session", "weekly_all", "weekly_scoped"}

const MaxWindowPercent = 200

const windowSlack = 24 * time.Hour

func SoundWindows(r UsageReport, now time.Time) []RemEnvLimit {
	var out []RemEnvLimit
	for _, l := range r.Limits {
		length := 7 * 24 * time.Hour
		if l.Kind == "session" {
			length = 5 * time.Hour
		}
		switch {
		case !slices.Contains(windowKinds, l.Kind):
		case math.IsNaN(l.Percent) || l.Percent < 0 || l.Percent > MaxWindowPercent:
		case len(l.Scope) > 64 || l.Kind != "weekly_scoped" && l.Scope != "":
		case !l.ResetsAt.IsZero() && (l.ResetsAt.Before(now.Add(-windowSlack)) || l.ResetsAt.After(now.Add(length+windowSlack))):
		default:
			out = append(out, l)
		}
	}
	return out
}
