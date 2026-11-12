package ui

import (
	"strconv"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const placesPlaceholder = "Type to find · a card, a tab, what you did"

const backHoldRepeat = 100 * time.Millisecond

func (u *UI) notePlaceDid(id core.ID, what string) {
	if id != "" {
		u.sink.Push(core.NoteOverviewDid{PaneID: id, Did: what})
	}
}

func (u *UI) openOverviewRecent() {
	entries := u.placeEntries()
	selected := 0
	if len(entries) > 1 && entries[0].current {
		selected = 1
	}
	u.openPopup(popupState{kind: popupRecent, places: true, entries: entries, recentAll: entries, selected: selected})
	u.popup.query.SingleLine, u.popup.query.Submit = true, true
}

func (u *UI) overviewRecentOpen() bool { return u.popup.kind == popupRecent && u.popup.places }

func (u *UI) placeEntries() []switcherEntry {
	n := u.state.Nav
	out := make([]switcherEntry, 0, len(n.Places))
	for i := len(n.Places) - 1; i >= 0; i-- {
		p := n.Places[i]
		label, detail := u.navLine(p)
		e := switcherEntry{id: "place:" + strconv.Itoa(i), label: label, detail: detail, tab: true, current: i == n.Cursor, ownFocus: true}
		switch o := p.Overview; {
		case o != nil && o.Card != "":
			if ag, ok := u.state.AgentForPane(o.Card); ok {
				e.dot, e.status = true, ag.Status
			}
		case o == nil:
			if _, t, open := u.tabByID(p.TabID); open {
				e.dot, e.status, e.noAgent = true, u.state.TabStatus(t.ID), tabKind(t) != core.PaneAgent
			}
		}
		delta, over := i-n.Cursor, p.Overview != nil
		e.open = func() {
			u.focusArea = areaPane
			if over {
				u.focusArea = areaOverview
			}
			if delta != 0 {
				u.navGo(core.NavigateSteps{Delta: delta})
			}
		}
		out = append(out, e)
	}
	return out
}

func (u *UI) overviewPlaceLine(o core.NavOverview) (string, string) {
	if o.Card == "" {
		return "Board", "the Overview"
	}
	s := ovShown{it: ovItem{PaneID: o.Card}}
	if !u.ovResolve(&s) {
		title := o.Title
		if title == "" {
			title = "a card"
		}
		return title, "card · closed since"
	}
	did := o.Did
	if did == "" {
		did = "read"
	}
	where := "the Overview"
	if s.space != nil && s.wt != nil {
		where = s.space.Name + " / " + s.wt.DisplayName()
	}
	return s.title, "card · " + did + " · " + where
}

func (u *UI) holdBack(now time.Time) bool {
	held := !u.backAt.IsZero() && now.Sub(u.backAt) < backHoldRepeat
	u.backAt = now
	switch {
	case !held:
		u.backHeld = false
		return false
	case !u.backHeld:
		u.backHeld = true
		u.navGo(core.NavigateForward{})
		u.openOverviewRecent()
	}
	return true
}
