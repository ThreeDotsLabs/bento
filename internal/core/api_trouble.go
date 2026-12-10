package core

import (
	"fmt"
	"strings"
	"time"
)

const (
	TroubleOverloaded  = "overloaded"
	TroubleRateLimited = "rate_limited"
	TroublePlanLimit   = "plan_limit"
	TroubleServer      = "server"
	TroubleKey         = "key"
	TroubleRequest     = "request"
	TroubleUnreachable = "unreachable"
	TroubleStalled     = "stalled"
	TroubleCut         = "cut"
)

type APITrouble struct {
	Kind    string
	Service string
	Line    string
	At      time.Time
	RetryAt time.Time
}

func (t APITrouble) None() bool { return t.Kind == "" }

func (t APITrouble) Words(now time.Time) string {
	who := t.Service
	if who == "" {
		who = "The API"
	}
	var s string
	switch t.Kind {
	case "":
		return ""
	case TroubleOverloaded:
		s = who + " is overloaded"
	case TroubleRateLimited:
		s = who + "'s rate limit"
	case TroublePlanLimit:
		s = "The plan's limit is reached"
		if !t.RetryAt.IsZero() {
			return s + " · resets " + resetWords(t.RetryAt, now)
		}
		return s
	case TroubleServer:
		s = who + " has trouble"
	case TroubleKey:
		s = who + " refused the key"
	case TroubleRequest:
		s = who + " refused the request"
	case TroubleUnreachable:
		s = "Can't reach " + who
	case TroubleStalled:
		return fmt.Sprintf("No answer from %s for %s", who, troubleSince(now.Sub(t.At)))
	case TroubleCut:
		s = who + "'s answer was cut off"
	default:
		s = who + ": " + t.Kind
	}
	if t.Line != "" && (t.Kind == TroubleRequest || t.Kind == TroubleServer || t.Kind == TroubleKey || t.Kind == TroubleUnreachable) {
		s += ": " + t.Line
	}
	if !t.RetryAt.IsZero() && t.RetryAt.After(now) {
		s += " · again in " + troubleSince(t.RetryAt.Sub(now))
	}
	return s
}

func resetWords(at, now time.Time) string {
	at = at.In(now.Location())
	if y, m, d := at.Date(); y == now.Year() && m == now.Month() && d == now.Day() {
		return at.Format("15:04")
	}
	return at.Format("2 Jan 15:04")
}

func (t APITrouble) Lasting(now time.Time) bool {
	switch t.Kind {
	case TroublePlanLimit:
		return t.RetryAt.IsZero() || now.Before(t.RetryAt)
	case TroubleKey:
		return true
	}
	return false
}

func troubleSince(d time.Duration) string {
	d = d.Round(time.Second)
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%d s", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%d:%02d", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%d h", int(d.Hours()))
}

type ReportAPITrouble struct {
	PaneID  ID
	Trouble APITrouble
}

func (ReportAPITrouble) isCommand() {}

func (a *applier) applyAPITrouble(cmd Command) error {
	c, ok := cmd.(ReportAPITrouble)
	if !ok {
		return ErrUnknownCommand
	}
	ag := a.s.agentByPane(c.PaneID)
	if ag == nil {
		return nil
	}
	t := c.Trouble
	t.Line = oneLine(t.Line)
	if ag.API == t {
		return nil
	}
	ag.API = t
	a.emit(PaneChanged{ag.PaneID})
	return nil
}

func oneLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	if r := []rune(s); len(r) > 160 {
		s = string(r[:159]) + "…"
	}
	return s
}
