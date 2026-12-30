package keytally

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

const (
	TipAfter     = 5
	TipWithin    = 7 * 24 * time.Hour
	TipNotBefore = 2 * 24 * time.Hour
	TipEvery     = 24 * time.Hour
)

type Moment struct {
	Now     time.Time
	TipsOn  bool
	HasKey  bool
	Covered bool
}

func Tip(t Tally, a keymap.Action, m Moment) bool {
	if !m.TipsOn || !m.HasKey || m.Covered {
		return false
	}
	if _, done := t.Tipped[Family(a)]; done {
		return false
	}
	if t.First.IsZero() || m.Now.Sub(t.First) < TipNotBefore {
		return false
	}
	if !t.LastTip.IsZero() && m.Now.Sub(t.LastTip) < TipEvery {
		return false
	}
	u := t.Of(a)
	if len(u.Hands) < TipAfter {
		return false
	}
	if u.Hands[len(u.Hands)-TipAfter].Before(m.Now.Add(-TipWithin)) {
		return false
	}
	return !t.keyPressed(a)
}

func (t Tally) keyPressed(a keymap.Action) bool {
	for other, u := range t.Actions {
		if !u.Key.IsZero() && Family(other) == Family(a) {
			return true
		}
	}
	return false
}

func Tipped(t *Tally, a keymap.Action, now time.Time) {
	if t.Tipped == nil {
		t.Tipped = map[keymap.Action]time.Time{}
	}
	t.Tipped[Family(a)] = now
	t.LastTip = now
}

var families = [][]keymap.Action{keymap.SelectTabActions, keymap.SelectSpaceActions}

func Family(a keymap.Action) keymap.Action {
	for _, f := range families {
		for _, m := range f {
			if m == a {
				return f[0]
			}
		}
	}
	return a
}
