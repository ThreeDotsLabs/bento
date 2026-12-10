package app

import (
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

const (
	passwordPollFocused = 100 * time.Millisecond
	passwordPollOther   = time.Second
	passwordSettle      = 200 * time.Millisecond
	passwordAwake       = 2 * time.Second
)

type passwordWatch struct {
	out          uint64
	awake        time.Time
	next         time.Time
	seen         bool
	since        time.Time
	typing       string
	typingSince  time.Time
	told, toldOn bool
}

func (a *App) passwordTold(now time.Time, ev agent.Event) {
	s, ok := a.sessions.lookup(ev.PaneID)
	if !ok {
		return
	}
	w := &s.password
	switch strings.TrimSpace(ev.Prompt) {
	case "on":
		w.told, w.toldOn = true, true
	case "off":
		w.told, w.toldOn = true, false
	default:
		return
	}
	w.next, w.awake = now, now.Add(passwordAwake)
}

func (a *App) tickPasswordPrompts(now time.Time) {
	a.endLostPrompts(now)
	a.typeHeld(now)
	a.tickCarries(now)
	a.tickStartLines(now)
	focused := a.focusedPane()
	for id, s := range a.sessions.each() {
		if s.term == nil {
			continue
		}
		p, ok := a.anyPane(id)
		if !ok {
			continue
		}
		w := &s.password
		if _, out := s.term.Cost(); out != w.out {
			w.out, w.awake = out, now.Add(passwordAwake)
		}
		if now.Before(w.next) {
			continue
		}
		every := passwordPollOther
		if id == focused {
			every = passwordPollFocused
		}
		w.next = now.Add(every)
		on, known := false, false
		switch {
		case s.exited, p.RemEnvLinkDown:
		case w.told:
			on, known = w.toldOn, true
		default:
			on, known = s.term.PasswordPrompt()
		}
		on = on && known
		switch {
		case !on:
			w.seen = false
			if p.PasswordPrompt {
				a.apply(now, core.PanePasswordPrompt{PaneID: id})
			}
		case p.PasswordPrompt:
		case !w.seen:
			w.seen, w.since = true, now
			if settle := now.Add(passwordSettle); settle.Before(w.next) {
				w.next = settle
			}
		case now.Sub(w.since) >= passwordSettle:
			w.seen = false
			a.apply(now, core.PanePasswordPrompt{PaneID: id, On: true})
		}
	}
}

func (a *App) passwordWake() (time.Time, bool) {
	var at time.Time
	ok := false
	for id, s := range a.sessions.each() {
		w := &s.password
		if s.term == nil || s.exited {
			continue
		}
		if w.typing != "" {
			if at2 := w.typingSince.Add(typeAtPromptWait); !ok || at2.Before(at) {
				at, ok = at2, true
			}
		}
		if w.next.IsZero() {
			continue
		}
		p, found := a.anyPane(id)
		if !found || !(p.PasswordPrompt || w.seen || w.next.Before(w.awake)) {
			continue
		}
		if !ok || w.next.Before(at) {
			at, ok = w.next, true
		}
	}
	return at, ok
}

func (a *App) focusedPane() core.ID {
	tab, ok := a.State.ActiveTab()
	if !ok {
		return ""
	}
	p, ok := tab.ActivePane()
	if !ok {
		return ""
	}
	return p.ID
}

func (a *App) endLostPrompts(now time.Time) {
	var lost []core.ID
	for _, id := range a.State.PanesAtPrompt() {
		s, ok := a.sessions.lookup(id)
		p, found := a.anyPane(id)
		if !ok || s.exited || !found || p.RemEnvLinkDown {
			lost = append(lost, id)
		}
	}
	for _, id := range lost {
		a.apply(now, core.PanePasswordPrompt{PaneID: id})
	}
	if a.State.SecureInput.TurnedOff && !a.State.AnyAtPrompt() {
		a.apply(now, core.PanePasswordPrompt{})
	}
}

const typeAtPromptWait = 2 * time.Second

func (a *App) typeAtPrompt(now time.Time, pane core.ID, text string) bool {
	if _, ok := a.anyPane(pane); !ok {
		return false
	}
	a.Terminal(pane)
	if a.toType == nil {
		a.toType = map[core.ID]heldCommand{}
	}
	a.toType[pane] = heldCommand{text: text, since: now}
	a.typeHeld(now)
	return true
}

type heldCommand struct {
	text  string
	since time.Time
}

func (a *App) typeHeld(now time.Time) {
	for id, h := range a.toType {
		if s, ok := a.sessions.lookup(id); ok && s.term != nil {
			s.password.typing, s.password.typingSince = h.text, now
			delete(a.toType, id)
		} else if _, ok := a.anyPane(id); !ok {
			delete(a.toType, id)
		}
	}
	for id, s := range a.sessions.each() {
		w := &s.password
		if w.typing == "" {
			continue
		}
		if s.exited || s.term == nil {
			w.typing = ""
			continue
		}
		if a.atPassword(id) || w.seen {
			continue
		}
		if !s.term.PromptEmpty() && now.Sub(w.typingSince) < typeAtPromptWait {
			continue
		}
		_ = s.term.Write([]byte(w.typing))
		w.typing = ""
	}
}
