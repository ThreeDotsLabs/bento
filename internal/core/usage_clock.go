package core

import "time"

type TickUsage struct{ At time.Time }

func (TickUsage) isCommand() {}

func (a *applier) applyUsageClock(cmd Command) error {
	c, ok := cmd.(TickUsage)
	if !ok {
		return ErrUnknownCommand
	}
	at := c.At
	if at.IsZero() {
		at = a.now
	}
	a.closeUsageHours(at)
	a.judgeUsage(at)
	return nil
}

func (s *State) NextUsageWake(now time.Time) (time.Time, bool) {
	var next time.Time
	at := func(t time.Time) {
		if !t.IsZero() && (next.IsZero() || t.Before(next)) {
			next = t
		}
	}
	if s.While != nil {
		at(s.While.Until)
	}
	if open := s.UsageRecord.Open; len(open.Rows) > 0 {
		at(open.Hour.Add(time.Hour))
	}
	for i := range s.Agents {
		ag := &s.Agents[i]
		if h := ag.Hold; h != nil {
			for _, r := range h.Reasons {
				at(r.Week)
			}
			if !h.Broke.IsZero() {
				at(h.Broke.Add(holdRetryGrace))
			}
		}
		if !ag.InTurn() && !ag.Hold.Holds() {
			continue
		}
		if acc, ok := s.PaneAccount(ag.PaneID); ok {
			if stale := s.usageReadAt(acc.ID).Add(UsageStaleAfter); stale.After(now) && !s.usageReadAt(acc.ID).IsZero() {
				at(stale.Add(time.Second))
			}
		}
	}
	return next, !next.IsZero()
}
