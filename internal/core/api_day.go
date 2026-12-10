package core

import (
	"fmt"
	"slices"
	"time"
)

type APIDay struct {
	Day        time.Time `json:"day"`
	Requests   int64     `json:"requests,omitempty"`
	Failed     int64     `json:"failed,omitempty"`
	Input      int64     `json:"input,omitempty"`
	Output     int64     `json:"output,omitempty"`
	CacheRead  int64     `json:"cacheRead,omitempty"`
	CacheWrite int64     `json:"cacheWrite,omitempty"`
	Cost       float64   `json:"cost,omitempty"`
	RemEnvs    []ID      `json:"remoteEnvironments,omitempty"`
}

func midnight(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

func (d APIDay) On(now time.Time) APIDay {
	if !d.Day.Equal(midnight(now)) {
		return APIDay{}
	}
	return d
}

func (d APIDay) Words() string {
	if d.Requests == 0 {
		return ""
	}
	s := fmt.Sprintf("Today · %d %s", d.Requests, plural(int(min(d.Requests, 2)), "request"))
	if total := d.Input + d.Output + d.CacheRead + d.CacheWrite; total > 0 {
		s += " · " + countWords(total) + " tokens"
		if in := d.Input + d.CacheRead + d.CacheWrite; in > 0 {
			s += fmt.Sprintf(", %d%% from cache", d.CacheRead*100/in)
		}
	}
	if d.Failed > 0 {
		s += fmt.Sprintf(" · %d failed", d.Failed)
	}
	return s
}

func (d APIDay) TokenDetails() string {
	input := d.Input + d.CacheRead + d.CacheWrite
	if input+d.Output == 0 {
		return ""
	}
	return "Tokens · " + countWords(input) + " input · " + countWords(d.Output) + " output"
}

func countWords(n int64) string {
	switch {
	case n < 1000:
		return fmt.Sprint(n)
	case n < 100_000:
		return trimZero(fmt.Sprintf("%.1f", float64(n)/1e3)) + " k"
	case n < 1_000_000:
		return fmt.Sprintf("%d k", n/1000)
	case n < 100_000_000:
		return trimZero(fmt.Sprintf("%.1f", float64(n)/1e6)) + " M"
	}
	return fmt.Sprintf("%d M", n/1_000_000)
}

func (m AccountMeter) TokenWords() string {
	if m.LifetimeTokens == nil {
		return ""
	}
	return "Account · " + countWords(*m.LifetimeTokens) + " tokens lifetime"
}

func trimZero(s string) string {
	if len(s) > 2 && s[len(s)-2:] == ".0" {
		return s[:len(s)-2]
	}
	return s
}

type CountAPIRequests struct {
	AccountID ID
	At        time.Time
	Add       APIDay
}

func (CountAPIRequests) isCommand() {}

func (a *applier) applyAPIDay(cmd Command) error {
	c, ok := cmd.(CountAPIRequests)
	if !ok {
		return ErrUnknownCommand
	}
	if _, ok := a.s.Account(c.AccountID); !ok || c.Add.Requests == 0 {
		return nil
	}
	at := c.At
	if at.IsZero() {
		at = a.now
	}
	m := a.s.AccountUsage[c.AccountID]
	d := m.Today.On(at)
	d.Day = midnight(at)
	d.Requests += c.Add.Requests
	d.Failed += c.Add.Failed
	d.Input += c.Add.Input
	d.Output += c.Add.Output
	d.CacheRead += c.Add.CacheRead
	d.CacheWrite += c.Add.CacheWrite
	d.Cost += c.Add.Cost
	d.RemEnvs = addRemEnvs(d.RemEnvs, c.Add.RemEnvs)
	m.Today = d
	if c.Add.Cost > 0 {
		m = m.addBilled(c.Add.Cost, at)
	}
	a.setMeter(c.AccountID, m)
	return nil
}

func addRemEnvs(remEnvs, more []ID) []ID {
	for _, h := range more {
		if !slices.Contains(remEnvs, h) {
			remEnvs = append(slices.Clip(remEnvs), h)
		}
	}
	return remEnvs
}
