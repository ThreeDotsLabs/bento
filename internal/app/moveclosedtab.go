package app

import (
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (a *App) closedMoveEnd(now time.Time, pane core.ID, agent, to, tail string) (core.Notice, bool) {
	tab, ok := a.State.TabOfPane(pane)
	if !ok {
		return core.Notice{}, false
	}
	if err := a.Dispatch(now, core.CloseTab{ID: tab.ID}); err != nil {
		return core.Notice{}, false
	}
	for _, x := range a.State.Notices {
		if x.Kind == core.CloseNoticeKind && slices.Contains(x.TabIDs, tab.ID) {
			_ = a.Dispatch(now, core.DismissNotice{ID: x.ID})
		}
	}
	n := core.Notice{Title: "Moved " + agent + " to " + to, Info: true, Until: now.Add(DoneNoticeFor),
		Body: agent + " is on " + to + " with its files: its tab is in Recent Tabs there." + tail}
	for _, r := range a.State.Recent {
		if r.TabID == tab.ID && a.State.CanReopen(r) {
			n.Open, n.OpenLabel = core.ReopenTab{ID: r.TabID, Agent: agent}, "Open Its Tab"
		}
	}
	return n, true
}

func (a *App) movedTo(run *continueRun) string {
	if _, target, ok := a.worktreeOf(run.pc.WorktreeID); ok {
		return a.State.PlaceName(target.RemEnv)
	}
	return core.ThisMac
}
