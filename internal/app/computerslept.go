package app

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/computerawake"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/notify"
)

const sleptSettle = time.Minute

const sleptApart = 3 * time.Minute

type awakeSleep struct {
	batterySince, lidSince, lowSince, hands time.Time
	before                                  []core.ComputerSlept
	woke                                    *core.ComputerSlept
}

const beforeKept = 4

func (s *awakeSleep) due() time.Time { return s.woke.To.Add(sleptSettle) }

func (a *App) tookComputerLook(l computerawake.Look) {
	r, now := &a.awake, a.now()
	since := func(at *time.Time, is bool) {
		switch {
		case !is:
			*at = time.Time{}
		case at.IsZero():
			*at = now
		}
	}
	since(&r.sleep.batterySince, l.Power.OnBattery)
	since(&r.sleep.lidSince, l.Power.LidClosed)
	r.power, r.sleep.hands = l.Power, l.Hands
}

func (a *App) noteBeforeSleep(now time.Time, rule core.ComputerAwakeRule) {
	r := &a.awake
	s := &r.sleep
	switch {
	case !r.mem.Low:
		s.lowSince = time.Time{}
	case s.lowSince.IsZero():
		s.lowSince = now
	}
	s.before = append(s.before, core.ComputerSlept{From: now, Agents: len(rule.Agents), Power: r.power, LidCovered: r.got.Lid == computerawake.Held,
		BatterySince: s.batterySince, LidSince: s.lidSince, LowSince: s.lowSince, HandsSince: s.hands})
	if n := len(s.before) - beforeKept; n > 0 {
		s.before = append(s.before[:0], s.before[n:]...)
	}
}

func (a *App) watchComputerSleeps() {
	sleeps := a.ComputerAwake.Sleeps(a.closing)
	crash.Go("hearing the computer's sleeps", func() {
		for {
			select {
			case z := <-sleeps:
				a.post(func() { a.computerSlept(z) })
			case <-a.closing.Done():
				return
			}
		}
	})
}

func (a *App) computerSlept(z computerawake.Slept) {
	s := &a.awake.sleep
	if !a.awake.since.IsZero() {
		a.awake.since = z.To
	}
	if s.woke != nil && z.From.Sub(s.woke.To) < sleptApart {
		s.woke.To = z.To
		return
	}
	for i := len(s.before) - 1; i >= 0; i-- {
		b := s.before[i]
		if b.From.After(z.From.Add(3 * time.Second)) {
			continue
		}
		if b.Agents == 0 || z.To.Sub(z.From) < core.ComputerSleptLeast {
			return
		}
		b.From, b.To, b.Reason = z.From, z.To, z.Reason
		s.woke = &b
		return
	}
}

func (a *App) tickComputerSlept(now time.Time) {
	s := &a.awake.sleep
	if s.woke == nil || now.Before(s.due()) && !a.HandsAt.After(s.woke.To) {
		return
	}
	title, line := s.woke.Words()
	s.woke = nil
	a.ring(now, ringing{
		ping:  core.Ping{ID: core.ComputerSleptPingID, Kind: core.PingSlept, Title: title, What: line},
		sound: notify.Done, custom: a.State.Settings.SoundDone,
		toast: notify.Toast{ID: string(core.ComputerSleptPingID), Title: title, Body: line},
	})
}
