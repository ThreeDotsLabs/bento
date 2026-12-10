package ui

import (
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const heldKeysWait = 500 * time.Millisecond

const heldKeysMissed = 3

type heldKeys struct {
	down           bool
	others         key.Modifiers
	drawnOthers    key.Modifiers
	since          time.Time
	frames, missed int
}

func modifierOf(n key.Name) key.Modifiers {
	switch n {
	case key.NameCtrl:
		return key.ModCtrl
	case key.NameAlt:
		return key.ModAlt
	case key.NameShift:
		return key.ModShift
	case key.NameCommand:
		return key.ModCommand
	case key.NameSuper:
		return key.ModSuper
	}
	return 0
}

func (u *UI) SeenKey(e key.Event) {
	if e.State == key.Press {
		u.line.keyCame(e.Name)
	}
	h := &u.held
	mod := modifierOf(e.Name)
	switch {
	case e.Name == keymap.HeldKey():
		if e.State != key.Press {
			h.down, h.since = false, time.Time{}
			return
		}
		if h.down {
			return
		}
		h.down, h.since, h.frames, h.missed = true, u.now, 0, 0
		if u.state.Settings.HeldKeysOff {
			h.since = time.Time{}
		}
		h.others |= e.Modifiers &^ keymap.HeldModifier()
	case mod != 0:
		if e.State == key.Press {
			h.others |= mod
		} else {
			h.others &^= mod
		}
	}
}

func (u *UI) heldKeysOut() { u.held.since = time.Time{} }

func (u *UI) ProgramGotKey() { u.heldKeysOut() }

func (u *UI) heldKeysShown(now time.Time) bool {
	h := &u.held
	switch {
	case u.state.Settings.HeldKeysOff:
		return false
	case h.since.IsZero(), now.Before(h.since.Add(heldKeysWait)):
		return false
	case u.Quiet, u.Modal() != "", u.AnyMenuOpen():
		return false
	case u.Term.OverLink(u.frameN):
		return false
	}
	return true
}

func (u *UI) heldKeysFrame(gtx layout.Context) {
	h := &u.held
	u.KeysHeld = u.heldKeysShown(u.now)
	h.drawnOthers = h.others
	if !u.KeysHeld {
		h.frames, h.missed = 0, 0
		if due := h.since.Add(heldKeysWait); !h.since.IsZero() && u.now.Before(due) {
			u.WakeAt(due)
		}
		return
	}
	h.frames++
}

func (u *UI) readHeldKeys(gtx layout.Context) {
	h := &u.held
	const any = key.ModCtrl | key.ModAlt | key.ModShift | key.ModCommand | key.ModSuper
	filters := append(u.heldFilters[:0],
		key.Filter{Name: key.NameCommand, Optional: any},
		key.Filter{Name: key.NameCtrl, Optional: any},
		key.Filter{Name: key.NameAlt, Optional: any},
		key.Filter{Name: key.NameSuper, Optional: any},
		key.Filter{Name: key.NameShift, Optional: any},
	)
	u.heldFilters = filters[:0]
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok {
			u.SeenKey(e)
		}
	}
	shown := u.heldKeysShown(gtx.Now)
	switch {
	case !u.KeysHeld:
		u.DropHeldKeys()
		if shown {
			u.WakeAt(gtx.Now)
		} else if due := h.since.Add(heldKeysWait); !h.since.IsZero() && gtx.Now.Before(due) {
			u.WakeAt(due)
		}
	case !shown:
		u.WakeAt(gtx.Now)
		u.DropHeldKeys()
	default:
		if h.others != h.drawnOthers {
			u.WakeAt(gtx.Now)
		}
		if u.KeysMissed && h.missed < heldKeysMissed {
			h.missed++
			u.WakeAt(gtx.Now)
		} else if !u.KeysMissed {
			h.missed = 0
		}
		m := op.Record(gtx.Ops)
		u.LayoutHeldKeys(gtx)
		keys := m.Stop()
		if on, _ := gtx.Values[kit.PictureKey].(bool); on {
			keys.Add(gtx.Ops)
		} else {
			op.Defer(gtx.Ops, keys)
		}
	}
}

func (u *UI) heldKeycap(id string, a keymap.Action) keymap.Keycap {
	km := u.Km()
	c := km.Chord(a)
	if c.IsZero() {
		return keymap.Keycap{}
	}
	switch id {
	case "btn:new-tab":
		if !u.tabsHaveKeys(uiview.AreaPane) {
			return keymap.Keycap{}
		}
	case "btn:terminal-new-tab":
		if !u.tabsHaveKeys(uiview.AreaTerminal) {
			return keymap.Keycap{}
		}
	}
	scopes := u.Scopes()
	if u.terminalHasKeys() {
		if u.keyIsThePrograms(a) {
			return keymap.Keycap{}
		}
		scopes = append([]keymap.Scope{keymap.Terminal}, scopes...)
	}
	e := key.Event{Name: c.Name, Modifiers: c.Mods, State: key.Press}
	got, ok := km.Match(e, scopes...)
	if c.Prefix {
		got, ok = km.MatchPrefixed(e, scopes...)
	}
	if !ok || got != a {
		return keymap.Keycap{}
	}
	return km.HeldKeycapWith(a, u.held.others)
}

func (u *UI) tabsHaveKeys(area uiview.FocusArea) bool {
	return (area == uiview.AreaTerminal) == (u.focusArea == uiview.AreaTerminal)
}

func (u *UI) terminalHasKeys() bool {
	return u.focusArea == uiview.AreaPane && u.terminalFocused() || u.focusArea == uiview.AreaConcierge || u.focusArea == uiview.AreaTerminal || u.Overview.FrontTerminal(&u.WindowView)
}
