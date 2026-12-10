package shipview

import (
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (u *ShipView) RowLineUnder(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, p core.RowProgress, left unit.Dp) layout.Dimensions {
	now := gtx.Now
	u.wakeForLine(gtx, p)
	if waits := core.ShownWaits(p.Waits, now); len(waits) > 0 {
		return layout.Inset{Top: 4}.Layout(gtx, u.WaitsBox("row-wait", waits, now, left))
	}
	if !p.RunShown(now) {
		return layout.Dimensions{}
	}
	n := core.Notice{ID: core.ID("row-run:" + string(it.ID)), Progress: p.Run}
	b := &u.CardWidgets(card.ID).RunSteps
	rows := make([]layout.FlexChild, 0, len(p.Run.Steps))
	for _, s := range p.Run.Steps {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.NoticeStep(gtx, n, s, b)
		}))
	}
	return layout.Inset{Top: 4, Left: left}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

func (u *ShipView) RowLineShows(gtx layout.Context, p core.RowProgress) bool {
	u.wakeForLine(gtx, p)
	return len(core.ShownWaits(p.Waits, gtx.Now)) > 0 || p.RunShown(gtx.Now)
}

func (u *ShipView) wakeForLine(gtx layout.Context, p core.RowProgress) {
	var next time.Time
	at := func(t time.Time) {
		if t.After(gtx.Now) && (next.IsZero() || t.Before(next)) {
			next = t
		}
	}
	for _, w := range p.Waits {
		if w.Ended.IsZero() {
			at(w.Since.Add(core.WaitShownAfter))
		} else {
			at(w.Ended.Add(time.Second))
		}
	}
	if p.Run != nil {
		at(p.Run.Started.Add(core.WaitShownAfter))
	}
	if !next.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: next})
	}
}
