package ui

import (
	"fmt"
	"math"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

func undoLeft(until, now time.Time) string {
	left := max(until.Sub(now), 0)
	secs := int(math.Ceil(left.Seconds()))
	if secs < 60 {
		return fmt.Sprintf("%d s", secs)
	}
	return fmt.Sprintf("%d min %d s", secs/60, secs%60)
}

func (u *UI) reopenClosedTab() {
	tab, r, removed, ok := u.state.LastClosed()
	if aside := u.state.SetAsideNow(u.now); len(aside) > 0 {
		at := tab.At
		if removed {
			at = r.At
		}
		if !ok || aside[0].At.After(at) {
			u.sink.Push(core.RestoreSetAside{ID: aside[0].ID})
			return
		}
	}
	switch {
	case !ok:
	case removed:
		u.sink.Push(core.UndoRemove{ID: r.Worktree.ID})
	default:
		u.CountUse(func(c *reportpb.Usage) { c.Tabs.Reopened++ })
		u.sink.Push(core.ReopenTab{ID: tab.TabID})
	}
}

func (u *UI) recentClosedDetail(r core.RecentTab, sp core.Space, wt core.Worktree) string {
	switch {
	case !r.ParkedUntil.IsZero() && u.now.Before(r.ParkedUntil):
		return "still running · killed in " + undoLeft(r.ParkedUntil, u.now) + " · " + recentDetail(r.Kind, sp, wt, false)
	case r.WentOnIn != "":
		return "went on in " + r.WentOnIn + " · " + recentDetail(r.Kind, sp, wt, false)
	}
	return recentDetail(r.Kind, sp, wt, true)
}
