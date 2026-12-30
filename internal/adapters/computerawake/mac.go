package computerawake

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/computerawake"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

type kind int

const (
	idleSleep kind = iota
	displaySleep
)

type macCalls interface {
	take(k kind, name string, timeout time.Duration) (id uint32, code int32)
	rearm(id uint32, name string, timeout time.Duration) (code int32)
	drop(id uint32) (code int32)
	setLid(awake bool) (code int32)
	lid() (closed, present bool)
	lidSleeps() (sleeps, known bool)
	external() (online, known bool)
	fullWake() (full, known bool)
	power() (battery, onBattery bool, percent int)
	sleepReason() string
	idle() int64
}

type mac struct {
	calls macCalls
	now   func() time.Time
	mark  lidMark

	mu   sync.Mutex
	ids  map[kind]assertion
	lid  bool
	shut shutLid
}

type shutLid struct{ since, last time.Time }

const lidWatched = 30 * time.Second

type assertion struct {
	id uint32
	at time.Time
}

func newMac(calls macCalls, now func() time.Time, mark lidMark) *mac {
	return &mac{calls: calls, now: now, mark: mark, ids: map[kind]assertion{}}
}

func (m *mac) Hold(_ context.Context, ask computerawake.Ask) (got computerawake.Answer) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if code := m.arm(idleSleep, ask.Name()); code != 0 {
		return computerawake.Answer{Idle: computerawake.Refused, Why: "IOPMAssertionCreateWithDescription: " + codeWords(code)}
	}
	got.Idle = computerawake.Held
	if ask.Display {
		got.Display = computerawake.Held
		if code := m.arm(displaySleep, ask.Name()); code != 0 {
			got.Display, got.Why = computerawake.Refused, "the display's assertion: "+codeWords(code)
		}
	} else if code := m.drop(displaySleep); code != 0 {
		got.Why = "the display's assertion stays: " + codeWords(code)
	}
	switch {
	case ask.Lid:
		got.Lid = computerawake.Held
		had, err := m.mark.put()
		if err != nil {
			got.Lid, got.Why = computerawake.Refused, "the lid's mark: "+err.Error()
			break
		}
		if code := m.calls.setLid(true); code != 0 {
			got.Lid, got.Why = computerawake.Refused, "the lid's setting: "+codeWords(code)
			if !had {
				_ = m.mark.remove()
			}
			break
		}
		m.lid, m.shut = true, shutLid{}
	case m.lid:
		if err := m.clearLid(); err != nil {
			got.Why = err.Error()
		}
	}
	return got
}

func (m *mac) arm(k kind, name string) (code int32) {
	was, had := m.ids[k]
	if had && m.now().Sub(was.at) < computerawake.Lease && m.calls.rearm(was.id, name, computerawake.Lease) == 0 {
		m.ids[k] = assertion{was.id, m.now()}
		return 0
	}
	id, code := m.calls.take(k, name, computerawake.Lease)
	if code != 0 {
		return code
	}
	if had {
		_ = m.calls.drop(was.id)
	}
	m.ids[k] = assertion{id, m.now()}
	return 0
}

func (m *mac) drop(k kind) (code int32) {
	was, had := m.ids[k]
	if !had {
		return 0
	}
	if code := m.calls.drop(was.id); code != 0 && m.now().Sub(was.at) < computerawake.Lease {
		return code
	}
	delete(m.ids, k)
	return 0
}

func (m *mac) clearLid() error {
	if !m.inUseShut() {
		if code := m.calls.setLid(false); code != 0 {
			return fmt.Errorf("the lid's setting stays: %s", codeWords(code))
		}
	}
	if err := m.mark.remove(); err != nil {
		return fmt.Errorf("the lid's mark stays: %w", err)
	}
	m.lid, m.shut = false, shutLid{}
	return nil
}

func (m *mac) inUseShut() bool {
	if closed, lid := m.calls.lid(); !lid || !closed {
		return false
	}
	online, known := m.calls.external()
	return known && online
}

func (m *mac) giveBack() error {
	if m.mark.path != "" {
		if there, err := m.mark.there(); err == nil && !there {
			return nil
		}
	}
	return m.clearLid()
}

func (m *mac) Release(context.Context) (err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.lid {
		err = m.clearLid()
	}
	for _, k := range []kind{displaySleep, idleSleep} {
		if code := m.drop(k); code != 0 && err == nil {
			err = fmt.Errorf("an assertion stays: %s", codeWords(code))
		}
	}
	return err
}

func (m *mac) HandOver(context.Context) (lid bool, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.lid {
		return false, nil
	}
	if err := m.mark.handOver(m.now()); err != nil {
		return false, fmt.Errorf("the lid's mark: %w", err)
	}
	return true, nil
}

func (m *mac) TakeLeft() (handed time.Time, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	there, err := m.mark.there()
	if err != nil || !there {
		return time.Time{}, err
	}
	if at, ok := m.mark.handedAt(); ok {
		if age := m.now().Sub(at); age >= 0 && age < computerawake.Lease && m.mark.hold() == nil {
			m.lid, m.shut = true, shutLid{}
			return at, nil
		}
	}
	return time.Time{}, m.clearLid()
}

func holdIdle(calls macCalls, d time.Duration) (drop func(), err error) {
	id, code := calls.take(idleSleep, computerawake.Ask{}.Name(), d)
	if code != 0 {
		return nil, fmt.Errorf("IOPMAssertionCreateWithDescription: %s", codeWords(code))
	}
	return func() { _ = calls.drop(id) }, nil
}

func (m *mac) watchLid(closed bool) {
	now, was := m.now(), m.shut
	m.shut = shutLid{}
	if !closed || m.lid {
		return
	}
	if there, err := m.mark.there(); err != nil || there {
		return
	}
	if full, known := m.calls.fullWake(); !full || !known {
		return
	}
	m.shut = shutLid{since: now, last: now}
	if !was.last.IsZero() && stayedAwake(now.Round(0).Sub(was.last.Round(0)), now.Sub(was.last)) {
		m.shut.since = was.since
	}
}

func stayedAwake(wall, awake time.Duration) bool {
	return awake >= 0 && awake <= 2*computerawake.Every && (wall-awake).Abs() < time.Second
}

func (m *mac) LidElsewhere() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	closed, lid := m.calls.lid()
	m.watchLid(lid && closed)
	if m.shut.last.Sub(m.shut.since) < lidWatched {
		return false
	}
	if sleeps, known := m.calls.lidSleeps(); sleeps || !known {
		return false
	}
	online, known := m.calls.external()
	return known && !online
}

func (m *mac) LidOutlives() bool { return true }

func (m *mac) Power(context.Context) core.ComputerPower {
	battery, on, percent := m.calls.power()
	closed, lid := m.calls.lid()
	m.mu.Lock()
	m.watchLid(lid && closed)
	m.mu.Unlock()
	return core.ComputerPower{
		Battery: battery, OnBattery: battery && on, Percent: max(percent, 0), PercentKnown: battery && percent >= 0,
		Lid: lid, LidClosed: lid && closed,
	}
}

func (m *mac) Hands() (time.Duration, bool) {
	n := m.calls.idle()
	return time.Duration(n), n >= 0
}

func (m *mac) Sleeps(ctx context.Context) <-chan computerawake.Slept {
	return sleeps(ctx, func() core.ComputerSleepReason { return sleepReason(m.calls.sleepReason()) })
}

func codeWords(code int32) string { return fmt.Sprintf("IOKit said 0x%x", uint32(code)) }
