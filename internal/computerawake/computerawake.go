package computerawake

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const (
	Every = 20 * time.Second
	Lease = 60 * time.Second
)

type Ask struct {
	Agents       int
	Display, Lid bool
}

func (a Ask) Name() string {
	switch a.Agents {
	case 0:
		return "Bento: agents are working"
	case 1:
		return "Bento: 1 agent is working"
	}
	return "Bento: " + strconv.Itoa(a.Agents) + " agents are working"
}

type Got int

const (
	NotAsked Got = iota
	Held
	Refused
	Blocked
	NoGuard
)

type Answer struct {
	Idle, Display, Lid Got
	Why                string
}

func (a Answer) Holds() bool { return a.Idle == Held }

type System interface {
	Hold(ctx context.Context, ask Ask) Answer
	Release(ctx context.Context) error
	HandOver(ctx context.Context) (lid bool, err error)
	TakeLeft() (handed time.Time, err error)
	LidElsewhere() bool
	LidOutlives() bool
	Power(ctx context.Context) core.ComputerPower
	Hands() (time.Duration, bool)
	Sleeps(ctx context.Context) <-chan Slept
}

type Slept struct {
	From, To time.Time
	Reason   core.ComputerSleepReason
}

var ErrOldGuard = errors.New("Bento's daemon is older and can't give the lid back")

type Guard interface {
	Watch(ctx context.Context) error
	Done(ctx context.Context) error
	HandOver(ctx context.Context, lid bool) error
	TookOver(ctx context.Context) error
}

type Holder struct {
	sys   System
	guard Guard
	now   func() time.Time

	mu      sync.Mutex
	closed  bool
	watched time.Time
	held    time.Time
	settled bool
}

func New(sys System, guard Guard, now func() time.Time) *Holder {
	return &Holder{sys: sys, guard: guard, now: now}
}

func (h *Holder) Start() (until time.Time, err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || !h.sys.LidOutlives() {
		return time.Time{}, nil
	}
	handed, err := h.sys.TakeLeft()
	if handed.IsZero() {
		return time.Time{}, err
	}
	h.watched = handed
	return handed.Add(Lease), err
}

func (h *Holder) Set(ctx context.Context, ask *Ask) Answer {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return Answer{}
	}
	defer h.settle(ctx)
	h.held = time.Time{}
	if ask == nil {
		return Answer{Why: said(h.release(ctx))}
	}
	want, unguarded := *ask, error(nil)
	elsewhere := want.Lid && h.sys.LidOutlives() && h.sys.LidElsewhere()
	if elsewhere {
		want.Lid = false
	}
	if want.Lid && h.sys.LidOutlives() {
		if unguarded = h.watch(ctx); unguarded != nil {
			want.Lid = false
		}
	}
	got := h.sys.Hold(ctx, want)
	if !got.Holds() {
		if err := h.release(ctx); err != nil && got.Why == "" {
			got.Why = err.Error()
		}
		if got.Lid == Held {
			got.Lid = Refused
		}
		if got.Display == Held {
			got.Display = Refused
		}
		return got
	}
	h.held = h.now()
	if got.Lid != Held {
		h.done(ctx)
	}
	if elsewhere {
		got.Lid = Held
	}
	if unguarded != nil {
		got.Lid, got.Why = NoGuard, unguarded.Error()
	}
	return got
}

func (h *Holder) watch(ctx context.Context) error {
	if h.guard == nil {
		return ErrOldGuard
	}
	err := h.guard.Watch(ctx)
	switch {
	case err == nil:
		h.watched = h.now()
		return nil
	case !errors.Is(err, ErrOldGuard) && !h.watched.IsZero() && h.now().Sub(h.watched) < Lease:
		return nil
	}
	return err
}

func (h *Holder) done(ctx context.Context) {
	if h.watched.IsZero() {
		return
	}
	h.watched = time.Time{}
	_ = h.guard.Done(ctx)
}

func (h *Holder) release(ctx context.Context) error {
	err := h.sys.Release(ctx)
	if err == nil {
		h.done(ctx)
	}
	return err
}

func (h *Holder) settle(ctx context.Context) {
	if h.settled || h.guard == nil || !h.sys.LidOutlives() {
		return
	}
	h.settled = h.guard.TookOver(ctx) == nil
}

func (h *Holder) Close(ctx context.Context) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return nil
	}
	h.closed = true
	defer h.settle(ctx)
	return h.release(ctx)
}

func (h *Holder) HandOver(ctx context.Context) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return nil
	}
	h.closed = true
	if h.held.IsZero() || h.now().Sub(h.held) >= Lease {
		return h.release(ctx)
	}
	lid, err := h.sys.HandOver(ctx)
	if err == nil && h.sys.LidOutlives() {
		if err = ErrOldGuard; h.guard != nil {
			err = h.guard.HandOver(ctx, lid)
		}
	}
	if err != nil {
		return errors.Join(err, h.release(ctx))
	}
	return nil
}

type Look struct {
	Power core.ComputerPower
	Hands time.Time
}

func (h *Holder) Look(ctx context.Context) Look {
	l := Look{Power: h.sys.Power(ctx)}
	if d, ok := h.sys.Hands(); ok {
		l.Hands = h.now().Add(-d)
	}
	return l
}

func said(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
