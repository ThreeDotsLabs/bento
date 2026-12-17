package app

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const secureHolderEvery = 2 * time.Second

type secureOwner struct {
	held       bool
	holderRead time.Time
	released   bool
}

func (a *App) tickSecureInput(now time.Time) {
	sys := a.SecureInput
	if sys == nil {
		return
	}
	want := a.State.SecureInputWanted() && !sys.Away() && !a.secure.released
	o := &a.secure
	switch {
	case want && !o.held:
		sys.Enable()
		o.held = true
		a.apply(now, core.SecureInputHeld{On: true})
	case !want && o.held:
		sys.Disable()
		o.held = false
		a.apply(now, core.SecureInputHeld{On: false})
	}
	if o.held {
		if a.State.SecureInput.Holder != "" {
			a.apply(now, core.SecureInputHolder{})
		}
		return
	}
	if now.Sub(o.holderRead) >= secureHolderEvery {
		o.holderRead = now
		a.apply(now, core.SecureInputHolder{Name: sys.Holder()})
	}
}

func (a *App) releaseSecureInput() {
	a.secure.released = true
	if a.SecureInput != nil && a.secure.held {
		a.SecureInput.Disable()
		a.secure.held = false
	}
}

func (a *App) KeysOutput() (pane core.ID, out uint64) {
	pane = a.State.SecureInput.KeysIn
	if pane == "" {
		return "", 0
	}
	s, ok := a.sessions.lookup(pane)
	if !ok {
		return "", 0
	}
	if out, ok = s.outBytes(); !ok {
		return "", 0
	}
	return pane, out
}
