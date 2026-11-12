package ui

import (
	"time"

	"gioui.org/io/key"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const (
	guardStill  = time.Second
	guardKeys   = 500 * time.Millisecond
	guardChoice = time.Second
	guardBlink  = 400 * time.Millisecond
	guardRepeat = 2 * time.Second
)

type ovArrival struct {
	handsAt time.Time
	down    map[key.Name]ovHeld
	card    core.ID
	arrived time.Time
	choice  bool
	heldAt  time.Time
	kept    core.ID
	keptAt  time.Time
}

type ovHeld struct {
	since, last time.Time
}

type ovBusy struct {
	menu, find, look, modal, press, window bool
}

func (b ovBusy) any() bool { return b.menu || b.find || b.look || b.modal || b.press || b.window }

func (g *ovArrival) touch(now time.Time) {
	if now.After(g.handsAt) {
		g.handsAt = now
	}
}

func (g *ovArrival) keyEvent(e key.Event, now time.Time) {
	g.touch(now)
	if g.down == nil {
		g.down = map[key.Name]ovHeld{}
	}
	switch e.State {
	case key.Press:
		h, held := g.down[e.Name]
		if !held || now.Sub(h.last) > guardRepeat {
			h.since = now
		}
		h.last = now
		g.down[e.Name] = h
	case key.Release:
		delete(g.down, e.Name)
	}
}

func (u *UI) OverviewHandsAt() time.Time { return u.overview.arrival.handsAt }

func (u *UI) HandsAt() time.Time {
	at := u.handsAt
	for _, h := range [...]time.Time{u.overview.arrival.handsAt, u.keyAt} {
		if h.After(at) {
			at = h
		}
	}
	return at
}

func (g *ovArrival) comes(ask core.ID, now time.Time, busy ovBusy, up bool) (come bool, wake time.Time) {
	if ask == "" || up {
		g.kept = ""
		return false, time.Time{}
	}
	if busy.any() {
		g.keep(ask, now)
		return false, time.Time{}
	}
	if at := g.handsAt.Add(guardStill); now.Before(at) {
		g.keep(ask, now)
		return false, at
	}
	g.kept = ""
	return true, time.Time{}
}

func settled(c core.DeckCard, now time.Time) (at time.Time, ok bool) {
	if c.Asks() {
		return time.Time{}, true
	}
	at = c.Turn.Since.Add(guardStill)
	return at, !now.Before(at)
}

func (g *ovArrival) keep(ask core.ID, now time.Time) {
	if g.kept != ask {
		g.kept, g.keptAt = ask, now
	}
}

func (g *ovArrival) arrive(id core.ID, now time.Time, choice bool) {
	g.card, g.arrived, g.choice = id, now, choice
}

func (g *ovArrival) passes(id core.ID, e key.Event, now time.Time) bool {
	if id != g.card || g.arrived.IsZero() {
		return true
	}
	held := false
	switch {
	case now.Sub(g.arrived) < guardKeys:
		held = true
	case g.choice && now.Sub(g.arrived) < guardChoice && answers(e):
		held = true
	default:
		if h, ok := g.down[e.Name]; ok && h.since.Before(g.arrived) {
			held = true
		}
	}
	if held {
		g.heldAt = now
	}
	return !held
}

func (g *ovArrival) heldOnTheWay(id core.ID, e key.Event, now time.Time) {
	if e.State != key.Press || e.Modifiers&^key.ModShift != 0 {
		return
	}
	if on, _ := g.guarding(id, now); on {
		g.heldAt = now
	}
}

func (g *ovArrival) textPasses(id core.ID, text string, now time.Time) bool {
	if id != g.card || g.arrived.IsZero() {
		return true
	}
	held := now.Sub(g.arrived) < guardKeys || g.choice && now.Sub(g.arrived) < guardChoice && isDigitText(text)
	if held {
		g.heldAt = now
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

func isDigitText(s string) bool { return len(s) == 1 && s[0] >= '1' && s[0] <= '9' }

func (g *ovArrival) guarding(id core.ID, now time.Time) (bool, time.Time) {
	if id != g.card || g.arrived.IsZero() {
		return false, time.Time{}
	}
	end := g.arrived.Add(guardKeys)
	if g.choice {
		end = g.arrived.Add(guardChoice)
	}
	return now.Before(end), end
}

func (g *ovArrival) blinking(now time.Time) bool {
	return !g.heldAt.IsZero() && now.Sub(g.heldAt) < guardBlink
}

func (g *ovArrival) pulsing(now time.Time, length time.Duration) (bool, float32) {
	if g.kept == "" || now.Sub(g.keptAt) >= length {
		return false, 0
	}
	return true, float32(now.Sub(g.keptAt)) / float32(length)
}

func choiceWait(t core.Turn) bool {
	switch t.For {
	case core.WaitPermission, core.WaitPlan, core.WaitQuestion:
		return true
	}
	return false
}
