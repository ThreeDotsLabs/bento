package core

import (
	"slices"
	"time"
)

const (
	MuteEndedPingID  ID = "mute:ended"
	StillMutedPingID ID = "mute:still"
)

type MuteNotifications struct {
	Until    time.Time
	NoEnd    bool
	For      time.Duration
	Tomorrow bool
}

func (MuteNotifications) isCommand() {}

type MuteTimeUp struct{}

func (MuteTimeUp) isCommand() {}

func TomorrowMorning(now time.Time) time.Time {
	y, m, d := now.Local().Date()
	return time.Date(y, m, d+1, 8, 0, 0, 0, time.Local)
}

func (st Settings) Muted(now time.Time) bool {
	return st.MuteNoEnd || now.Before(st.MutedUntil)
}

func (st Settings) MuteEnded(now time.Time) bool {
	return !st.MuteNoEnd && !st.MutedUntil.IsZero() && !now.Before(st.MutedUntil)
}

func (a *applier) mute(c MuteNotifications) {
	st := &a.s.Settings
	switch {
	case c.NoEnd:
	case c.For > 0:
		c.Until = a.now.Add(c.For)
	case c.Tomorrow:
		c.Until = TomorrowMorning(a.now)
	}
	switch {
	case !c.NoEnd && c.Until.IsZero():
		st.MutedAt = time.Time{}
	case !st.Muted(a.now):
		st.MutedAt = a.now
	}
	st.MutedUntil, st.MuteNoEnd = c.Until.Round(0), c.NoEnd
	if c.NoEnd {
		st.MutedUntil = time.Time{}
	}
	a.dropPings("dismissed", func(p Ping) bool { return p.ID == StillMutedPingID })
	a.emit(SettingsChanged{})
}

func (s *State) CameWhileMuted() []HistoryEntry {
	since := s.Settings.MutedAt
	if since.IsZero() {
		return nil
	}
	var out []HistoryEntry
	for i := len(s.History) - 1; i >= 0; i-- {
		e := s.History[i]
		if !e.Unseen() || e.At.Before(since) {
			continue
		}
		if !slices.ContainsFunc(out, func(o HistoryEntry) bool { return o.Stack == e.Stack }) {
			out = append(out, e)
		}
	}
	slices.SortStableFunc(out, func(x, y HistoryEntry) int {
		switch {
		case x.Waiting() && !y.Waiting():
			return -1
		case y.Waiting() && !x.Waiting():
			return 1
		}
		return 0
	})
	return out
}
