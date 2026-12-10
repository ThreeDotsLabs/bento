package app

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const StaleMoveKind = "stale-move"

func (a *App) moveAsksAgain(now time.Time, ev core.MoveAsksAgain) {
	a.logWaitingMove(ev.PaneID, "asks again after "+core.MoveAskedAtWords(ev.Since, now)+": "+ev.Why)
	to := a.moveTargetName(ev.PaneID)
	a.apply(now, core.AddNotice{Notice: core.Notice{
		Title:   core.MoveAsksAgainTitle(ev.Agent, to),
		Body:    core.MoveAsksAgainBody(ev.Agent, ev.Since, now),
		Kind:    StaleMoveKind,
		PaneIDs: []core.ID{ev.PaneID},
		Actions: []core.NoticeAction{
			{Label: "Move Now", Cmd: core.MoveNow{PaneID: ev.PaneID}},
			{Label: "Cancel", Cmd: core.CancelContinue{PaneID: ev.PaneID}, Plain: true},
		},
		NoNotNow: true,
	}})
}

func (a *App) tickStaleMoveNotices(now time.Time) {
	var gone []core.ID
	for _, n := range a.State.Notices {
		if n.Kind != StaleMoveKind || len(n.PaneIDs) == 0 {
			continue
		}
		if _, _, p, ok := a.State.Pane(n.PaneIDs[0]); ok && p.ContinueNext != nil && p.ContinueNext.AsksAgain {
			continue
		}
		gone = append(gone, n.ID)
	}
	for _, id := range gone {
		a.apply(now, core.DismissNotice{ID: id})
	}
}

func (a *App) moveAskedBy(pane core.ID) string {
	_, _, p, ok := a.State.MovePane(pane)
	if !ok || p.ContinueNext == nil {
		return "unknown"
	}
	switch pc := p.ContinueNext; {
	case pc.AskedBy != "":
		return pc.AskedBy
	case pc.CardID != "":
		return "the agent's card " + string(pc.CardID)
	}
	return "unknown"
}
