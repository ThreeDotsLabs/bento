package core

import (
	"fmt"
	"time"
)

type ComputerSleepReason string

const (
	ComputerSleepUnknown ComputerSleepReason = ""
	ComputerSleepChosen  ComputerSleepReason = "chosen"
	ComputerSleepLid     ComputerSleepReason = "lid"
	ComputerSleepIdle    ComputerSleepReason = "idle"
	ComputerSleepHeat    ComputerSleepReason = "heat"
	ComputerSleepLow     ComputerSleepReason = "low"
)

type ComputerSlept struct {
	From, To                                     time.Time
	Reason                                       ComputerSleepReason
	Agents                                       int
	Power                                        ComputerPower
	LidCovered                                   bool
	BatterySince, LidSince, LowSince, HandsSince time.Time
}

const ComputerSleptLeast = time.Minute

func (s ComputerSlept) Words() (title, line string) {
	title = "This Mac slept for " + sleptFor(s.To.Sub(s.From))
	line = "1 agent was working and goes on now."
	if s.Agents != 1 {
		line = fmt.Sprintf("%d agents were working and go on now.", s.Agents)
	}
	if why := s.why(); why != "" {
		line = why + " " + line
	}
	return title, line
}

func (s ComputerSlept) why() string {
	at := func(t time.Time) string {
		if t.IsZero() {
			t = s.From
		}
		t, to := t.Local(), s.To.Local()
		if to.Sub(t) < 24*time.Hour {
			return t.Format("15:04")
		}
		return SinceWords(t, to)
	}
	p := s.Power
	switch {
	case s.Reason == ComputerSleepChosen:
		return "You put it to sleep at " + at(s.From) + "."
	case s.Reason == ComputerSleepHeat:
		return "It got too hot at " + at(s.From) + "."
	case s.Reason == ComputerSleepLow, p.OnBattery && !s.LowSince.IsZero():
		return "Its battery ran low at " + at(s.LowSince) + "."
	case p.OnBattery && p.LidClosed && !s.LidSince.After(s.BatterySince):
		return "It went on battery at " + at(s.BatterySince) + " with its lid closed."
	case p.LidClosed && !s.LidCovered:
		return "You closed its lid at " + at(s.LidSince) + "."
	case s.Reason == ComputerSleepLid:
		return "You closed its lid at " + at(s.From) + "."
	case s.Reason == ComputerSleepIdle && p.OnBattery && !s.HandsSince.IsZero():
		return "It was on battery, with nobody at it from " + at(s.HandsSince) + "."
	}
	return ""
}

func sleptFor(d time.Duration) string {
	d = d.Round(time.Minute)
	h, m := int(d/time.Hour), int(d%time.Hour/time.Minute)
	switch {
	case h >= 48:
		if h%24 == 0 {
			return fmt.Sprintf("%d days", h/24)
		}
		return fmt.Sprintf("%d days %d h", h/24, h%24)
	case h == 0:
		return fmt.Sprintf("%d min", m)
	case m == 0:
		return fmt.Sprintf("%d h", h)
	}
	return fmt.Sprintf("%d h %d min", h, m)
}
