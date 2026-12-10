package windowview

import (
	"strconv"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const PlacesPlaceholder = "Type to find · a card, a tab, what you did"

const backHoldRepeat = 100 * time.Millisecond

func (u *WindowView) notePlaceDid(id core.ID, what string) {
	if id != "" {
		u.Sink().Push(core.NoteOverviewDid{PaneID: id, Did: what})
	}
}

func (u *WindowView) PlaceEntries() []uiview.SwitcherEntry {
	n := u.State().Nav
	out := make([]uiview.SwitcherEntry, 0, len(n.Places))
	for i := len(n.Places) - 1; i >= 0; i-- {
		p := n.Places[i]
		label, detail := u.NavLine(p)
		e := uiview.SwitcherEntry{Id: "place:" + strconv.Itoa(i), Label: label, Detail: detail, Tab: true, Current: i == n.Cursor, OwnFocus: true}
		switch o := p.Overview; {
		case o != nil && o.Card != "":
			if ag, ok := u.State().AgentForPane(o.Card); ok {
				e.Dot, e.Status = true, ag.Status
			}
		case o == nil:
			if _, t, open := u.TabByID(p.TabID); open {
				e.Dot, e.Status, e.NoAgent = true, u.State().TabStatus(t.ID), TabKind(t) != core.PaneAgent
			}
		}
		delta, reach := u.State().NavSteps(i)
		over := p.Overview != nil
		e.Open = func() {
			u.SetFocusArea(uiview.AreaPane)
			if over {
				u.SetFocusArea(uiview.AreaOverview)
			}
			if reach && delta != 0 {
				u.NavGo(core.NavigateSteps{Delta: delta})
			}
		}
		out = append(out, e)
	}
	return out
}

func (u *WindowView) OverviewPlaceLine(o core.NavOverview) (string, string) {
	if o.Card == "" {
		return "Board", "the Overview"
	}
	s := OvShown{It: OvItem{PaneID: o.Card}}
	if !u.OvResolve(&s) {
		title := o.Title
		if title == "" {
			title = "a card"
		}
		if u.State().Reachable(core.NavPlace{Overview: &o}) {
			return title, "card · closed · reopens"
		}
		return title, "card · closed since"
	}
	did := o.Did
	if did == "" {
		did = "read"
	}
	where := "the Overview"
	if s.Space != nil && s.wt != nil {
		where = s.Space.Name + " / " + s.wt.DisplayName()
	}
	return s.Title, "card · " + did + " · " + where
}

func (u *WindowView) HoldBack(now time.Time) bool {
	held := !u.BackAt.IsZero() && now.Sub(u.BackAt) < backHoldRepeat
	u.BackAt = now
	switch {
	case !held:
		u.BackHeld = false
		return false
	case !u.BackHeld:
		u.BackHeld = true
		u.NavGo(core.NavigateForward{})
		u.OpenOverviewRecent()
	}
	return true
}
