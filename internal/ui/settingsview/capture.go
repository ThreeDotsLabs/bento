package settingsview

import (
	"gioui.org/io/key"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

type CaptureState struct {
	Action   keymap.Action
	Chord    keymap.Chord
	Cleared  bool
	Prefix   keymap.Chord
	Awaiting bool
}

type CaptureOutcome int

const (
	CaptureContinue CaptureOutcome = iota
	CaptureAssign
	CaptureCancel
)

func (c *CaptureState) Handle(e key.Event) CaptureOutcome {
	if e.State != key.Press {
		return CaptureContinue
	}
	ch, isKey := keymap.FromEvent(e)
	switch {
	case e.Name == key.NameEscape && e.Modifiers == 0:
		return CaptureCancel
	case c.Awaiting:
		if isKey {
			ch.Prefix = true
			c.Chord, c.Awaiting = ch, false
		}
		return CaptureContinue
	case isKey && c.Action != keymap.Prefix && !c.Prefix.IsZero() && ch == c.Prefix:
		c.Chord, c.Cleared, c.Awaiting = keymap.Chord{}, false, true
		return CaptureContinue
	case (e.Name == key.NameReturn || e.Name == key.NameEnter) && e.Modifiers == 0:
		if c.Chord.IsZero() && !c.Cleared {
			return CaptureContinue
		}
		return CaptureAssign
	case e.Name == key.NameDeleteBackward && e.Modifiers == 0 && c.Chord.IsZero():
		c.Cleared = true
		return CaptureContinue
	}
	if isKey {
		c.Chord, c.Cleared = ch, false
	}
	return CaptureContinue
}

func (c *CaptureState) Conflict(km keymap.Keymap) (keymap.Action, bool) {
	return km.Conflict(c.Chord, c.Action)
}
