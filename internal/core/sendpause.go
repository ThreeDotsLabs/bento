package core

import (
	"fmt"
	"time"
)

const (
	DefaultSendPause        = 2000 * time.Millisecond
	DefaultWorkingSendPause = 4000 * time.Millisecond
	MaxSendPause            = 5 * time.Second
	SendPauseStep           = 500 * time.Millisecond
)

func (s Settings) SendPauseFor(working bool) time.Duration {
	if working {
		return pauseOf(s.WorkingPause, s.WorkingPauseOff, DefaultWorkingSendPause)
	}
	return pauseOf(s.SendPause, s.SendPauseOff, DefaultSendPause)
}

func pauseOf(ms int, off bool, def time.Duration) time.Duration {
	switch {
	case off:
		return 0
	case ms > 0:
		return time.Duration(ms) * time.Millisecond
	}
	return def
}

type SetSendPauses struct {
	Send, Working time.Duration
}

func (SetSendPauses) isCommand() {}

func (a *applier) setSendPauses(c SetSendPauses) error {
	st := &a.s.Settings
	for _, p := range []struct {
		d   time.Duration
		def time.Duration
		ms  *int
		off *bool
	}{
		{c.Send, DefaultSendPause, &st.SendPause, &st.SendPauseOff},
		{c.Working, DefaultWorkingSendPause, &st.WorkingPause, &st.WorkingPauseOff},
	} {
		if p.d < 0 || p.d > MaxSendPause || p.d%SendPauseStep != 0 {
			return ValidationError{fmt.Sprintf("a send's pause is 0 to 5 s in half seconds, not %v", p.d)}
		}
		*p.ms, *p.off = 0, p.d == 0
		if p.d != p.def && p.d != 0 {
			*p.ms = int(p.d / time.Millisecond)
		}
	}
	a.emit(SettingsChanged{})
	return nil
}
