package windowview

import (
	"slices"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const askCarryFor = 3 * time.Second

func (w *PaneAsks) answeredOnKeys(now time.Time) {
	front := w.frontItem().key
	w.carry = w.carry[:0]
	for _, it := range w.Items {
		if it.key != front {
			w.carry = append(w.carry, it.key)
		}
	}
	w.carryAt = now
	w.ringEnd()
}

func (w *PaneAsks) ringNext(next string, now time.Time) {
	carried := !w.walked && !w.Folded && w.home != uiview.PromptOverview && !w.carryAt.IsZero() && now.Sub(w.carryAt) < askCarryFor && slices.Contains(w.carry, next)
	w.carry, w.carryAt = w.carry[:0], time.Time{}
	w.ringEnd()
	if carried {
		w.moved = next
	}
}

func (w *PaneAsks) ringEnd() {
	w.moved, w.handed = "", w.handed[:0]
}

func (w *PaneAsks) ringMoved() bool {
	return w.moved != "" && !w.Folded && w.moved == w.frontItem().key
}

func (w *PaneAsks) ringKeys() []key.Event {
	if len(w.handed) == 0 || !w.ringMoved() {
		w.handed = w.handed[:0]
		return nil
	}
	keys := slices.Clone(w.handed)
	w.handed = w.handed[:0]
	return keys
}

func (u *WindowView) ringWalk(pane core.ID) *PaneAsks {
	w := u.Asks[uiview.PromptKey{Caller: pane, Home: uiview.PromptHomeOf(pane)}]
	if w == nil || w.moved == "" {
		return nil
	}
	if !w.ringMoved() || w.Frame+1 < u.FrameN() {
		w.ringEnd()
		return nil
	}
	return w
}

func (u *WindowView) AskRing(k uiview.PromptKey) bool {
	w := u.Asks[k]
	return w != nil && w.ringMoved()
}

func (u *WindowView) AskRingKeys(k uiview.PromptKey) []key.Event {
	w := u.Asks[k]
	if w == nil {
		return nil
	}
	return w.ringKeys()
}

func (u *WindowView) AskAnsweredOnKeys(k uiview.PromptKey, now time.Time) {
	if w := u.Asks[k]; w != nil {
		w.answeredOnKeys(now)
	}
}

func ringAnswerKey(e key.Event) bool {
	if e.Modifiers != 0 {
		return false
	}
	switch e.Name {
	case key.NameLeftArrow, key.NameRightArrow, key.NameReturn, key.NameEnter:
		return true
	}
	return slices.Contains(askDigits[:], e.Name)
}

func (u *WindowView) RingKey(gtx layout.Context, pane core.ID, e key.Event) bool {
	w := u.ringWalk(pane)
	if w == nil || modifierKey(e.Name) {
		return false
	}
	if !ringAnswerKey(e) {
		if e.State != key.Press {
			return false
		}
		if u.Km().Chord(keymap.TerminalRerun).Matches(e) {
			return false
		}
		w.ringEnd()
		u.WakeAt(gtx.Now)
		return false
	}
	if e.State != key.Press {
		return true
	}
	if slices.Contains(askDigits[:], e.Name) {
		w.digitFrame = u.FrameN()
	}
	w.handed = append(w.handed, e)
	u.WakeAt(gtx.Now)
	return true
}

func (u *WindowView) RingText(gtx layout.Context, pane core.ID, text string) bool {
	digit := len(text) == 1 && slices.Contains(askDigits[:], key.Name(text))
	w := u.Asks[uiview.PromptKey{Caller: pane, Home: uiview.PromptHomeOf(pane)}]
	if digit && w != nil && w.digitFrame != 0 && u.FrameN() <= w.digitFrame+1 {
		return true
	}
	if w = u.ringWalk(pane); w == nil {
		return false
	}
	if digit {
		return true
	}
	w.ringEnd()
	u.WakeAt(gtx.Now)
	return false
}

func (u *WindowView) RingGone(pane core.ID) {
	if w := u.Asks[uiview.PromptKey{Caller: pane, Home: uiview.PromptHomeOf(pane)}]; w != nil && w.moved != "" {
		w.ringEnd()
		w.away = u.Term.WindowOut
	}
}

func (u *WindowView) askWindowFocus(gtx layout.Context, pane core.ID, w *PaneAsks, front askItem) {
	if !u.Term.WindowOut {
		if w.away {
			w.away = false
			w.landed = gtx.Now
			u.WakeAt(gtx.Now)
		}
		return
	}
	held := w.moved != "" || w.tabOn || gtx.Focused(&w.keysTag)
	if front.Kind == uiview.SlotPrompt && gtx.Focused(&u.PromptStateOf(pane, w.home).Tag) {
		held = true
	}
	if !held {
		return
	}
	w.ringEnd()
	w.away = true
	u.PromptGiveKeysBack(pane)
}
