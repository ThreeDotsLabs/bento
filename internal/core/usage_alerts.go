package core

import (
	"fmt"
	"strings"
	"time"
)

func (a *applier) alertUsage(account ID, limits []UsageLimit, now time.Time) {
	u := &a.s.Usage
	prefs := a.s.Settings.UsagePrefs()
	if u.Fired == nil {
		u.Fired = map[string]UsageFired{}
	}
	say := func(alert UsageAlert, lim UsageLimit) {
		alert.AccountID, alert.Who = account, a.s.usageAlertWho(account)
		alert.Limit, alert.Others = lim, others(UsageSnapshot{Limits: limits}, lim.Key())
		a.emit(alert)
	}
	for _, lim := range limits {
		key := firedKey(account, lim.Key())
		fired, had := u.Fired[key]
		if had && !sameCycle(fired.ResetsAt, lim.ResetsAt) {
			ended := windowMove(fired.ResetsAt, lim.ResetsAt, now) == windowNext
			if ended && prefs.Reset && (len(fired.Thresholds) > 0 || fired.Pace) && !a.s.holdsSayReset(account, fired.ResetsAt) {
				say(UsageAlert{Kind: UsageWindowReset}, lim)
			}
			fired = UsageFired{}
			u.Samples = dropSamples(u.Samples, key)
		}
		fired.ResetsAt = lim.ResetsAt
		if !lim.weekLong() {
			u.addSample(UsageSample{Key: key, At: now, Percent: lim.Percent, ResetsAt: lim.ResetsAt})
		}

		var crossed int
		for _, th := range []int{prefs.Warn, prefs.Alert, 100} {
			if lim.Percent >= float64(th) && !containsInt(fired.Thresholds, th) {
				fired.Thresholds = append(fired.Thresholds, th)
				crossed = th
			}
		}
		if crossed > 0 && prefs.Thresholds {
			kind := UsageThresholdCrossed
			if crossed == 100 {
				kind = UsageLimitReached
			}
			say(UsageAlert{Kind: kind, Threshold: crossed}, lim)
		}

		if !fired.Pace && lim.Percent < 100 && !lim.ResetsAt.IsZero() {
			if alert, heading := a.paceAlert(account, lim, key, now); heading {
				fired.Pace = true
				if prefs.Pace {
					say(alert, lim)
				}
			}
		}
		u.Fired[key] = fired
	}
	u.Samples = pruneSamples(u.Samples, now)
}

func firedKey(account ID, limit string) string {
	if account == TerminalAccountID(AgentClaude) {
		return limit
	}
	return rateKey(account, limit)
}

func (u *Usage) addSample(s UsageSample) {
	for i := len(u.Samples) - 1; i >= 0; i-- {
		last := &u.Samples[i]
		if last.Key != s.Key {
			continue
		}
		if last.At.Truncate(time.Minute).Equal(s.At.Truncate(time.Minute)) {
			*last = s
			return
		}
		break
	}
	u.Samples = append(u.Samples, s)
}

func (s *State) usageAlertWho(account ID) string {
	acc, ok := s.Account(account)
	if !ok {
		return ""
	}
	if len(s.MacAccounts(acc.Agent))+len(s.ProjectAccounts(acc.Agent)) > 1 {
		return acc.Name
	}
	if acc.Agent.Name() == string(AgentClaude) {
		return "Claude usage"
	}
	return s.AgentTypeName(acc.Agent) + " usage"
}

func (e UsageAlert) who() string {
	if e.Who == "" {
		return "Claude usage"
	}
	return e.Who
}

func (a *applier) paceAlert(account ID, lim UsageLimit, samples string, now time.Time) (UsageAlert, bool) {
	if lim.weekLong() {
		f, _ := a.s.UsageForecast(account, lim.Key())
		return UsageAlert{Kind: UsagePaceWarning, Forecast: f}, f.Kind == ForecastLikely
	}
	eta, ok := usagePace(a.s.Usage.Samples, samples, now, lim.Length())
	return UsageAlert{Kind: UsagePaceWarning, ETA: eta}, ok && eta.Before(lim.ResetsAt)
}

func (e UsageAlert) paceText(now time.Time) (title, body string) {
	name := e.Limit.Name()
	if e.Forecast.Kind != ForecastLikely {
		return fmt.Sprintf("%s: %s will run out", e.who(), name),
			fmt.Sprintf("At this pace ~%s, %s before the reset", FormatClock(e.ETA, now), FormatDuration(e.Limit.ResetsAt.Sub(e.ETA)))
	}
	words := ForecastWords(e.Forecast, e.Limit.ResetsAt, now.Location())
	return fmt.Sprintf("%s: %s likely full before it resets", e.who(), name),
		strings.ToUpper(words[:1]) + words[1:] + " · resets " + dayPart(e.Limit.ResetsAt, now.Location())
}
