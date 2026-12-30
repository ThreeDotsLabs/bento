package core

import (
	"time"
)

type Subagent struct {
	Type        string
	Since       time.Time
	StartMissed bool
}

func SubagentLines(subs []Subagent, now time.Time) []string {
	if len(subs) == 0 {
		return nil
	}
	lines := make([]string, 0, len(subs))
	for _, s := range subs {
		lines = append(lines, subagentLine(s, now))
	}
	return lines
}

func subagentLine(s Subagent, now time.Time) string {
	name := s.Type
	if name == "" {
		name = "Subagent"
	}
	d := max(now.Sub(s.Since), 0)
	if d < time.Minute {
		if s.StartMissed {
			return name + " · seen just now"
		}
		return name + " · just started"
	}
	ran := AgeLabel(d)
	if s.StartMissed {
		ran = "over " + ran
	}
	return name + " · " + ran
}

func SubagentLinesChangeAt(subs []Subagent, now time.Time) time.Time {
	var at time.Time
	for _, s := range subs {
		d := max(now.Sub(s.Since), 0)
		next := s.Since.Add((d/time.Minute + 1) * time.Minute)
		if at.IsZero() || next.Before(at) {
			at = next
		}
	}
	return at
}

const ShellUnread = "(a command bento could not read)"

func ShellLines(commands []string) []string {
	if len(commands) == 0 {
		return nil
	}
	lines := make([]string, 0, len(commands))
	for _, c := range commands {
		if c == "" {
			c = ShellUnread
		}
		lines = append(lines, c)
	}
	return lines
}
