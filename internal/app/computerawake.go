package app

import (
	"context"
	"errors"
	"log/slog"
	"reflect"
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/computerawake"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
)

const awakeLookEvery = time.Second

const (
	awakeCallWait  = 40 * time.Second
	awakeCloseWait = 5 * time.Second
)

type awakeRun struct {
	holder  *computerawake.Holder
	ready   bool
	first   bool
	firstBy time.Time
	power   core.ComputerPower
	mem     core.ComputerAwakeMemory
	sleep   awakeSleep
	bySelf  selfAwake
	looked  time.Time
	owed    bool
	calling bool
	asked   *computerawake.Ask
	renewed time.Time
	got     computerawake.Answer
	since   time.Time
	stuck   bool
}

func (a *App) tickComputerAwake(now time.Time) {
	r := &a.awake
	if a.ComputerAwake == nil {
		return
	}
	if r.holder == nil {
		r.holder = computerawake.New(a.ComputerAwake, daemonLidGuard{a}, a.clock)
		a.awakeCall(func(ctx context.Context) func() {
			until, err := r.holder.Start()
			if err != nil {
				slog.Warn("the lid's setting an earlier Bento may have left", "err", err)
			}
			l := r.holder.Look(ctx)
			return func() {
				r.ready, r.first, r.firstBy = true, true, until
				if until.IsZero() {
					r.firstBy = a.now().Add(computerawake.Lease)
				}
				a.tookComputerLook(l)
			}
		})
		a.watchComputerSleeps()
	}
	if !r.ready {
		return
	}
	a.tickComputerSlept(now)
	a.tickSelfAwake(now)
	if now.Sub(r.looked) < awakeLookEvery && !r.looked.IsZero() {
		r.owed = true
		return
	}
	r.looked, r.owed = now, false
	a.lookComputerAwake(now)
}

func (a *App) lookComputerAwake(now time.Time) {
	r := &a.awake
	var rule core.ComputerAwakeRule
	rule, r.mem = a.State.ComputerAwakeRule(r.power, r.mem, now)
	var want *computerawake.Ask
	if rule.Hold {
		want = &computerawake.Ask{Agents: len(rule.Agents), Display: rule.Display, Lid: rule.Lid}
		if want.Agents == 0 && r.asked != nil {
			want.Agents = r.asked.Agents
		}
	}
	due := now.Sub(r.renewed) >= computerawake.Every
	waits := r.first && want == nil && now.Before(r.firstBy) && a.State.Settings.ComputerAwake.On && a.State.AgentsResuming()
	if !r.calling && !waits && (!reflect.DeepEqual(want, r.asked) || due && (a.State.Settings.ComputerAwake.On || r.stuck || r.first)) {
		r.asked, r.renewed, r.first = want, now, false
		a.awakeCall(func(ctx context.Context) func() {
			got := r.holder.Set(ctx, want)
			l := r.holder.Look(ctx)
			return func() { a.awakeAnswered(want, got, l) }
		})
	}
	a.noteBeforeSleep(now, rule)
	a.sayComputerAwake(now, rule)
}

func (a *App) awakeCall(f func(context.Context) func()) {
	r := &a.awake
	r.calling = true
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), awakeCallWait)
		defer cancel()
		then := f(ctx)
		a.post(func() {
			r.calling = false
			then()
			r.looked = a.now()
			a.lookComputerAwake(a.now())
		})
	})
}

func (a *App) awakeAnswered(ask *computerawake.Ask, got computerawake.Answer, l computerawake.Look) {
	r := &a.awake
	if got.Why != "" && got != r.got {
		slog.Warn("keeping the computer awake", "asked", ask, "got", got)
	}
	switch {
	case !got.Holds():
		r.since = time.Time{}
	case r.since.IsZero():
		r.since = a.now()
	}
	r.stuck = ask == nil && got.Why != ""
	if ask != nil || !a.State.Settings.ComputerAwake.On {
		r.got = got
	} else {
		r.got = computerawake.Answer{Idle: keepRefusal(r.got.Idle), Display: keepRefusal(r.got.Display), Lid: keepRefusal(r.got.Lid), Why: r.got.Why}
	}
	a.tookComputerLook(l)
}

func keepRefusal(g computerawake.Got) computerawake.Got {
	if g == computerawake.Held {
		return computerawake.NotAsked
	}
	return g
}

func (a *App) sayComputerAwake(now time.Time, rule core.ComputerAwakeRule) {
	r := &a.awake
	st := core.ComputerAwakeStatus{Known: true, Rule: rule, Power: r.power, Since: r.since,
		Held: r.got.Holds(), Refused: r.got.Idle == computerawake.Refused, Blocked: r.got.Idle == computerawake.Blocked,
		Display: r.got.Display == computerawake.Refused}
	if !st.Held {
		st.BySelf = r.bySelf.names
	}
	switch r.got.Lid {
	case computerawake.NoGuard:
		st.Lid = core.ComputerLidOldDaemon
	case computerawake.Refused:
		if st.Held {
			st.Lid = core.ComputerLidRefused
		}
	}
	if st.Lid == core.ComputerLidOK && a.ComputerAwake.LidOutlives() && a.helperRun.lidUnguarded() {
		st.Lid = core.ComputerLidOldDaemon
	}
	if reflect.DeepEqual(st, a.State.ComputerAwake) {
		return
	}
	a.apply(now, core.ComputerAwakeNow{Status: st})
}

func (a *App) computerAwakeWake() (time.Time, bool) {
	r := &a.awake
	if at, ok := a.nextComputerLook(); r.sleep.woke == nil || ok && at.Before(r.sleep.due()) {
		return at, ok
	}
	return r.sleep.due(), true
}

func (a *App) nextComputerLook() (time.Time, bool) {
	r := &a.awake
	switch {
	case a.ComputerAwake == nil || !r.ready || r.calling:
		return time.Time{}, false
	case !a.State.Settings.ComputerAwake.On && r.asked == nil && !r.stuck && !r.first:
		return time.Time{}, false
	case r.owed:
		return r.looked.Add(awakeLookEvery), true
	}
	at := r.renewed.Add(computerawake.Every)
	if end, ok := r.mem.ComputerAwakeDue(); ok && r.asked != nil && end.Before(at) && end.After(r.looked) {
		at = end
	}
	return latest(at, r.looked.Add(awakeLookEvery)), true
}

func latest(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func (a *App) letComputerSleep(restart bool) {
	h := a.awake.holder
	if h == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), awakeCloseWait)
	defer cancel()
	if restart {
		if err := h.HandOver(ctx); err != nil {
			slog.Warn("keeping the computer awake across the restart", "err", err)
		}
		return
	}
	if err := h.Close(ctx); err != nil {
		slog.Warn("letting the computer sleep as Bento quits", "err", err)
	}
}

type daemonLidGuard struct{ a *App }

func (g daemonLidGuard) word(held bool) error {
	h := &g.a.helperRun
	h.relayMu.Lock()
	lid, guards, attached := h.lid, h.guardsLid, h.relay != ""
	h.relayMu.Unlock()
	switch {
	case attached && (!guards || lid == nil):
		return computerawake.ErrOldGuard
	case lid == nil:
		return errors.New("Bento isn't attached to its daemon")
	}
	return lid(held)
}

func (g daemonLidGuard) Watch(context.Context) error { return g.word(true) }
func (g daemonLidGuard) Done(context.Context) error  { return g.word(false) }

func (g daemonLidGuard) HandOver(_ context.Context, lid bool) error { return g.restarts(true, lid) }
func (g daemonLidGuard) TookOver(context.Context) error             { return g.restarts(false, false) }

func (g daemonLidGuard) restarts(restarting, lid bool) error {
	h := &g.a.helperRun
	h.relayMu.Lock()
	say, bridges, attached := h.awakeHandOver, h.bridgesAwake, h.relay != ""
	h.relayMu.Unlock()
	switch {
	case attached && (!bridges || say == nil):
		return computerawake.ErrOldGuard
	case say == nil:
		return errors.New("Bento isn't attached to its daemon")
	}
	return say(restarting, lid)
}

func (h *helperRun) lidUnguarded() bool {
	h.relayMu.Lock()
	defer h.relayMu.Unlock()
	return h.relay != "" && !h.guardsLid
}

func guardsLid(capabilities []string) bool {
	return slices.Contains(capabilities, remenvapi.HelperLid)
}

func bridgesAwake(capabilities []string) bool {
	return slices.Contains(capabilities, remenvapi.HelperAwakeHandOver)
}
