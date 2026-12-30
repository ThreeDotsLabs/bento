package machelper

import (
	"context"
	"log"
	"sync"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/computerawake"
)

const lidLookEvery = 5 * time.Second

type lidGuard struct {
	clear    func() error
	holdIdle func(d time.Duration) (drop func(), err error)
	now      func() time.Time
	alive    func(pid int) bool
	log      *log.Logger

	mu        sync.Mutex
	until     time.Time
	pid       int
	handed    bool
	idle      func()
	idleUntil time.Time
}

type lidHand struct {
	Until     time.Time `json:"until"`
	PID       int       `json:"pid"`
	Handed    bool      `json:"handed,omitempty"`
	IdleUntil time.Time `json:"idleUntil,omitzero"`
}

func newLidGuard(clear func() error, now func() time.Time) *lidGuard {
	return &lidGuard{clear: clear, now: now, alive: func(pid int) bool { return syscall.Kill(pid, 0) == nil }}
}

func (g *lidGuard) told(held bool, pid int) {
	if g == nil {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	switch {
	case held:
		g.until, g.pid, g.handed = g.now().Add(computerawake.Lease), pid, false
	case pid == g.pid || g.handed:
		g.until, g.handed = time.Time{}, false
	}
}

func (g *lidGuard) handedOver(lid bool, pid int) {
	if g == nil {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if lid {
		g.until, g.pid, g.handed = g.now().Add(computerawake.Lease), pid, true
	}
	g.holdIdleLocked(g.now().Add(computerawake.Lease))
}

func (g *lidGuard) tookOver() {
	if g == nil {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.dropIdleLocked()
}

func (g *lidGuard) holdIdleLocked(until time.Time) {
	d := until.Sub(g.now())
	if g.holdIdle == nil || d <= 0 {
		return
	}
	drop, err := g.holdIdle(min(d, computerawake.Lease))
	if err != nil {
		if g.log != nil {
			g.log.Printf("holding off this Mac's idle sleep while Bento restarts: %v", err)
		}
		return
	}
	g.dropIdleLocked()
	g.idle, g.idleUntil = drop, until
}

func (g *lidGuard) dropIdleLocked() {
	if g.idle != nil {
		g.idle()
	}
	g.idle, g.idleUntil = nil, time.Time{}
}

func (g *lidGuard) bridges() bool {
	if g == nil {
		return false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.idle != nil || g.handed
}

func (g *lidGuard) left(pid int) {
	if g == nil || pid == 0 {
		return
	}
	time.AfterFunc(time.Second, g.look)
}

func (g *lidGuard) look() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.idle != nil && !g.now().Before(g.idleUntil) {
		g.dropIdleLocked()
	}
	if g.until.IsZero() || g.now().Before(g.until) && (g.handed || g.pid == 0 || g.alive(g.pid)) {
		return
	}
	why := "bento is gone or stopped renewing it"
	if g.handed {
		why = "bento restarted and no other took it over"
	}
	g.giveBackLocked(why)
}

func (g *lidGuard) giveBackLocked(why string) {
	err := g.clear()
	if g.log != nil {
		g.log.Printf("the setting that keeps this Mac awake with its lid closed is cleared, %s: %v", why, err)
	}
	if err == nil {
		g.until, g.handed = time.Time{}, false
	}
}

func (g *lidGuard) watch(ctx context.Context) {
	tick := time.NewTicker(lidLookEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			g.look()
		}
	}
}

func (g *lidGuard) end() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.dropIdleLocked()
	if !g.until.IsZero() {
		g.giveBackLocked("Bento's daemon ends")
	}
}

func (g *lidGuard) hand() *lidHand {
	if g == nil {
		return nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.until.IsZero() && g.idle == nil {
		return nil
	}
	return &lidHand{Until: g.until, PID: g.pid, Handed: g.handed, IdleUntil: g.idleUntil}
}

func (g *lidGuard) take(h *lidHand) {
	if h == nil {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.until, g.pid, g.handed = h.Until, h.PID, h.Handed
	g.holdIdleLocked(h.IdleUntil)
}

func (g *lidGuard) retire() {
	if g == nil {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.until, g.handed = time.Time{}, false
	g.dropIdleLocked()
}
