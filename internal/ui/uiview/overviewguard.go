package uiview

import (
	"time"

	"gioui.org/io/key"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

const (
	GuardStill  = time.Second
	guardKeys   = 500 * time.Millisecond
	GuardChoice = time.Second
	GuardBlink  = 400 * time.Millisecond
	GuardRepeat = 2 * time.Second
)

type OvArrival struct {
	HandsAt time.Time
	down    map[key.Name]ovHeld
	Card    core.ID
	arrived time.Time
	Choice  bool
	HeldAt  time.Time
	kept    core.ID
	keptAt  time.Time
}

type ovHeld struct {
	since, last time.Time
}

type OvBusy struct {
	Menu, Find, Look, Modal, Press, Window bool
}

func (b OvBusy) any() bool { return b.Menu || b.Find || b.Look || b.Modal || b.Press || b.Window }

func (g *OvArrival) Touch(now time.Time) {
	if now.After(g.HandsAt) {
		g.HandsAt = now
	}
}

func (g *OvArrival) KeyEvent(e key.Event, now time.Time) {
	g.Touch(now)
	if g.down == nil {
		g.down = map[key.Name]ovHeld{}
	}
	switch e.State {
	case key.Press:
		h, held := g.down[e.Name]
		if !held || now.Sub(h.last) > GuardRepeat {
			h.since = now
		}
		h.last = now
		g.down[e.Name] = h
	case key.Release:
		delete(g.down, e.Name)
	}
}

func (g *OvArrival) Comes(ask core.ID, now time.Time, busy OvBusy, up bool) (come bool, wake time.Time) {
	if ask == "" || up {
		g.kept = ""
		return false, time.Time{}
	}
	if busy.any() {
		g.keep(ask, now)
		return false, time.Time{}
	}
	if at := g.HandsAt.Add(GuardStill); now.Before(at) {
		g.keep(ask, now)
		return false, at
	}
	g.kept = ""
	return true, time.Time{}
}

func (g *OvArrival) keep(ask core.ID, now time.Time) {
	if g.kept != ask {
		g.kept, g.keptAt = ask, now
	}
}

func (g *OvArrival) Arrive(id core.ID, now time.Time, choice bool) {
	g.Card, g.arrived, g.Choice = id, now, choice
}

func (g *OvArrival) Passes(id core.ID, e key.Event, now time.Time) bool {
	if id != g.Card || g.arrived.IsZero() {
		return true
	}
	held := false
	switch {
	case now.Sub(g.arrived) < guardKeys:
		held = true
	case g.Choice && now.Sub(g.arrived) < GuardChoice && answers(e):
		held = true
	default:
		if h, ok := g.down[e.Name]; ok && h.since.Before(g.arrived) {
			held = true
		}
	}
	if held {
		g.HeldAt = now
	}
	return !held
}

func (g *OvArrival) HeldOnTheWay(id core.ID, e key.Event, now time.Time) {
	if e.State != key.Press || e.Modifiers&^key.ModShift != 0 {
		return
	}
	if on, _ := g.Guarding(id, now); on {
		g.HeldAt = now
	}
}

func (g *OvArrival) TextPasses(id core.ID, text string, now time.Time) bool {
	if id != g.Card || g.arrived.IsZero() {
		return true
	}
	held := now.Sub(g.arrived) < guardKeys || g.Choice && now.Sub(g.arrived) < GuardChoice && IsDigitText(text)
	if held {
		g.HeldAt = now
	}
	return !held
}

func answers(e key.Event) bool {
	switch e.Name {
	case key.NameReturn, key.NameEnter, key.NameEscape:
		return true
	}
	return len(e.Name) == 1 && e.Name[0] >= '1' && e.Name[0] <= '9'
}

func IsDigitText(s string) bool { return len(s) == 1 && s[0] >= '1' && s[0] <= '9' }

func (g *OvArrival) Guarding(id core.ID, now time.Time) (bool, time.Time) {
	if id != g.Card || g.arrived.IsZero() {
		return false, time.Time{}
	}
	end := g.arrived.Add(guardKeys)
	if g.Choice {
		end = g.arrived.Add(GuardChoice)
	}
	return now.Before(end), end
}

func (g *OvArrival) Blinking(now time.Time) bool {
	return !g.HeldAt.IsZero() && now.Sub(g.HeldAt) < GuardBlink
}

func (g *OvArrival) Pulsing(now time.Time, length time.Duration) (bool, float32) {
	if g.kept == "" || now.Sub(g.keptAt) >= length {
		return false, 0
	}
	return true, float32(now.Sub(g.keptAt)) / float32(length)
}
