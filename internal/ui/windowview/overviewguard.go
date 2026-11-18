package windowview

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *WindowView) OverviewHandsAt() time.Time { return u.Overview.Arrival.HandsAt }

func (u *WindowView) HandsAt() time.Time {
	at := u.WindowHandsAt()
	for _, h := range [...]time.Time{u.Overview.Arrival.HandsAt, u.KeyAt()} {
		if h.After(at) {
			at = h
		}
	}
	return at
}

func Settled(c core.DeckCard, now time.Time) (at time.Time, ok bool) {
	if c.Asks() {
		return time.Time{}, true
	}
	at = c.Turn.Since.Add(uiview.GuardStill)
	return at, !now.Before(at)
}

func ChoiceWait(t core.Turn) bool {
	switch t.For {
	case core.WaitPermission, core.WaitPlan, core.WaitQuestion:
		return true
	}
	return false
}
