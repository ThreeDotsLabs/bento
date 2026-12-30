package ui

import (
	"image"
	"slices"
	"time"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) shipCardInFront() (wt core.ID, up bool) {
	if u.OverviewOpen() {
		return "", false
	}
	h, ok := u.main.home(u)
	if !ok {
		return "", false
	}
	if tab, ok := h.activeTab(); !ok || len(tab.Panes) == 0 || tab.Active().Kind != core.PaneShip {
		return "", false
	}
	_, shown := u.state.ShipShown(h.wt.ID)
	return h.wt.ID, shown || u.state.ShipDrafts[h.wt.ID]
}

func (u *UI) cardHolds(wt core.ID, b *shipview.NoticeButtons, n core.Notice) bool {
	card, shown := u.state.ShipShown(wt)
	if shown && !uiview.ShipTabOpen(card) && !card.Running() {
		return false
	}
	if n.Suggestion != "" {
		return true
	}
	if of, _, ok := u.state.NoticeRow(n); ok && of.ID == card.ID {
		return false
	}
	return !b.AnswersCard && (n.WorktreeID != wt || n.Info && n.Kind != core.PushKind)
}

func (u *UI) answers(n core.Notice, hands time.Time) bool {
	if hands.IsZero() {
		return false
	}
	since := u.now.Sub(hands)
	failed := !n.Info && (n.Line == core.NoticeLineByInfo || n.Line == core.NoticeLineFailed)
	return since <= settingsAnswerFor || since <= settingsFailFor && failed && !slices.Contains(elsewhereKinds, n.Kind)
}

func (u *UI) shipCardDrawn(a *tabArea, size image.Point) {
	if _, ok := u.shipCardInFront(); ok {
		u.footAsks = append(u.footAsks, image.Rect(0, size.Y-u.ShipFootH, size.X, size.Y).Add(a.paneAt))
	}
}

func (u *UI) holdPings(gtx layout.Context, shown []core.Ping) (held bool) {
	_, held = u.shipCardInFront()
	if !held {
		for id := range u.pingsBehind {
			u.sink.Push(core.HoverPing{ID: id, Back: true, At: gtx.Now})
		}
		clear(u.pingsBehind)
		return false
	}
	for _, p := range shown {
		if p.Until.IsZero() || u.pingsBehind[p.ID] {
			continue
		}
		if u.pingsBehind == nil {
			u.pingsBehind = map[core.ID]bool{}
		}
		u.pingsBehind[p.ID] = true
		u.sink.Push(core.HoverPing{ID: p.ID, Hover: true, Back: true, At: gtx.Now})
	}
	return true
}

func (u *UI) waitWords() string {
	if u.balloonsWaiting == 0 {
		return ""
	}
	waits := kit.Plural(u.balloonsWaiting, "balloon waits", "balloons wait")
	if u.SettingsOpen() {
		return waits + " until you close Settings"
	}
	if _, up := u.shipCardInFront(); up {
		return waits + " until you leave Ship"
	}
	return ""
}
