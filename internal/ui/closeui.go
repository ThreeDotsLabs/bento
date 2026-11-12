package ui

import (
	"fmt"
	"math"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func undoable(n core.Notice) bool {
	return n.Kind == core.CloseNoticeKind || n.Kind == core.DeleteNoticeKind
}

func undoLeft(until, now time.Time) string {
	left := max(until.Sub(now), 0)
	secs := int(math.Ceil(left.Seconds()))
	if secs < 60 {
		return fmt.Sprintf("%d s", secs)
	}
	return fmt.Sprintf("%d min %d s", secs/60, secs%60)
}

func forWords(d time.Duration) string {
	secs := int(math.Round(max(d, 0).Seconds()))
	switch {
	case secs < 60:
		return fmt.Sprintf("%d s", secs)
	case secs%60 == 0:
		return fmt.Sprintf("%d min", secs/60)
	}
	return fmt.Sprintf("%d min %d s", secs/60, secs%60)
}

func closeBody(n core.Notice, d time.Duration) string {
	body := n.Body
	if n.Until.IsZero() {
		return body
	}
	if body != "" {
		body += " · "
	}
	body += "Undo for " + forWords(d)
	if n.Kind == core.CloseNoticeKind {
		body += ", then killed"
	}
	return body
}

func (u *UI) reopenClosedTab() {
	tab, r, removed, ok := u.state.LastClosed()
	switch {
	case !ok:
	case removed:
		u.sink.Push(core.UndoRemove{ID: r.Worktree.ID})
	default:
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
