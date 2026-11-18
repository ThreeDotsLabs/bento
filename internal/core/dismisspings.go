package core

import (
	"fmt"
	"slices"
	"time"
)

type DismissPings struct{}

type RestorePings struct {
	Pings  []Ping
	Seen   []ID
	Notice ID
}

func (DismissPings) isCommand() {}
func (RestorePings) isCommand() {}

const DismissedNoticeKind = "dismissed-notices"

const DismissUndoFor = 10 * time.Second

func (a *applier) dismissPings() {
	var shown []Ping
	for _, p := range a.s.Pings {
		if p.Shown {
			shown = append(shown, p)
		}
	}
	if len(shown) == 0 {
		return
	}
	a.dropPings("dismissed", func(p Ping) bool { return p.Shown })
	var seen []ID
	for i := range a.s.History {
		e := &a.s.History[i]
		if e.Seen {
			continue
		}
		if slices.ContainsFunc(shown, func(p Ping) bool { return e.Stack == p.Stack() || p.CardID != "" && e.CardID == p.CardID }) {
			e.Seen = true
			seen = append(seen, e.ID)
		}
	}
	if len(seen) > 0 {
		a.emit(HistoryChanged{})
	}
	id := a.s.newID("notice")
	a.s.Notices = append(a.s.Notices, Notice{
		ID: id, Kind: DismissedNoticeKind, Info: true, Until: a.now.Add(DismissUndoFor),
		Title:   fmt.Sprintf("Dismissed %d %s", len(shown), plural(len(shown), "notification")),
		Body:    dismissedBody(shown),
		Actions: []NoticeAction{{Label: "Undo", Cmd: RestorePings{Pings: shown, Seen: seen, Notice: id}}},
	})
	a.emit(NoticesChanged{})
}

func dismissedBody(shown []Ping) string {
	where := "It's in Notifications"
	if len(shown) > 1 {
		where = fmt.Sprintf("All %d are in Notifications", len(shown))
	}
	waiting := 0
	for _, p := range shown {
		if p.Kind == PingInput || p.Kind == PingApproval {
			waiting++
		}
	}
	switch waiting {
	case 0:
		return where
	case 1:
		return where + " · 1 still waits for you"
	}
	return fmt.Sprintf("%s · %d still wait for you", where, waiting)
}

func (a *applier) restorePings(c RestorePings) {
	a.dropNotice(c.Notice)
	var back []Ping
	for _, p := range c.Pings {
		if slices.ContainsFunc(a.s.Pings, func(q Ping) bool { return q.ID == p.ID }) {
			continue
		}
		p.Held = false
		if !p.Until.IsZero() {
			p.Until = a.now.Add(PingFade)
		}
		back = append(back, p)
	}
	if len(back) > 0 {
		a.s.Pings = append(back, a.s.Pings...)
		a.emit(PingsChanged{})
	}
	changed := false
	for i := range a.s.History {
		if e := &a.s.History[i]; e.Seen && slices.Contains(c.Seen, e.ID) {
			e.Seen, changed = false, true
		}
	}
	if changed {
		a.emit(HistoryChanged{})
	}
}
