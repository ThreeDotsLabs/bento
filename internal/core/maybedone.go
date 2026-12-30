package core

import (
	"slices"
	"strconv"
	"time"
)

const MayBeDoneAfter = 5 * time.Minute

func stillAfter(ag *Agent, turn time.Duration) time.Duration {
	if ag.Activity == BackgroundActivity {
		return max(turn, MayBeDoneAfter)
	}
	return turn
}

type AgentStill struct {
	AgentID ID
	Since   time.Time
}

func (AgentStill) isCommand() {}

func (s *State) MayBeDone(ag *Agent) bool {
	return ag != nil && !ag.StillSince.IsZero() && s.StillCounts(ag)
}

func (s *State) StillCounts(ag *Agent) bool {
	return ag.Status == Working && !ag.Resuming && !ag.Asleep && s.AgentStatus(ag) == Working && !s.RowFaint(ag) && !s.inSilentEngine(ag.PaneID)
}

func (s *State) inSilentEngine(paneID ID) bool {
	for i := range s.Engines {
		if f := &s.Engines[i]; f.Silent != nil && slices.Contains(f.Silent.Panes, paneID) {
			return true
		}
	}
	return false
}

func (s *State) StillSince(ag *Agent, out, now time.Time, turn time.Duration) time.Time {
	if !s.StillCounts(ag) {
		return time.Time{}
	}
	last := out
	for _, at := range []time.Time{ag.TurnAt, ag.ActivityAt, ag.HeardAt} {
		if at.After(last) {
			last = at
		}
	}
	if last.IsZero() || now.Sub(last) < stillAfter(ag, turn) {
		return time.Time{}
	}
	return last
}

func (s *State) StillDue(ag *Agent, out time.Time, turn time.Duration) time.Time {
	if !s.StillCounts(ag) || !ag.StillSince.IsZero() {
		return time.Time{}
	}
	last := out
	for _, at := range []time.Time{ag.TurnAt, ag.ActivityAt, ag.HeardAt} {
		if at.After(last) {
			last = at
		}
	}
	if last.IsZero() {
		return time.Time{}
	}
	return last.Add(stillAfter(ag, turn))
}

func MayBeDoneWords(program string, since, now time.Time) string {
	still := "over 30 s"
	if m := int(now.Sub(since) / time.Minute); m > 0 {
		still = strconv.Itoa(m) + " min"
	}
	return program + " may be done: its screen has been still for " + still + "."
}

func (a *applier) applyMayBeDone(cmd Command) error {
	switch c := cmd.(type) {
	case AgentStill:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		if !c.Since.IsZero() && ag.Status != Working {
			return nil
		}
		if !ag.StillSince.Equal(c.Since) {
			ag.StillSince = c.Since
			a.emit(PaneChanged{ag.PaneID})
		}
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) markStillIdle(ag *Agent) {
	if !a.s.MayBeDone(ag) {
		return
	}
	a.setStatus(ag, Idle)
	a.emit(TurnChanged{ag.ID})
}
