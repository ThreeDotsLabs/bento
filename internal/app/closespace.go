package app

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/notify"
)

func (a *App) spaceClosed(ev core.SpaceClosed) {
	if len(ev.InterruptPanes) > 0 {
		a.interruptParked(ev.InterruptPanes)
	}
	a.closeOrphans()
	if !ev.Kept {
		a.endSpace(ev.ID)
	}
}

func (a *App) endSpace(id core.ID) {
	a.closeOrphans()
	delete(a.sbx.vm.used, id)
	a.stopVM(id)
}

func (a *App) tickClosedSpaces(now time.Time) {
	if due := a.State.ClosedSpacesDue(now); len(due) > 0 {
		a.apply(now, core.ExpireClosedSpaces{IDs: due})
	}
}

func (a *App) spaceReopened(now time.Time, id core.ID) {
	sp, ok := a.State.Space(id)
	if !ok {
		return
	}
	for _, wt := range sp.Worktrees {
		a.resumePanes(now, wt)
	}
}

func (a *App) resumePanes(now time.Time, wt core.Worktree) {
	for _, t := range wt.Tabs {
		for _, p := range t.Panes {
			if s, ok := a.parked[p.ID]; ok {
				a.unpark(now, p.ID, s)
				a.Notify.Log.Record(notify.Entry{At: now, Event: "undo", Key: string(p.ID)})
				continue
			}
			switch {
			case p.Kind == core.PaneAgent:
				a.startAgent(now, p.ID, true)
			case p.Kind == core.PaneShell && p.AgentID != "" && p.SessionID == "":
				a.apply(now, core.DetachAgent{PaneID: p.ID})
			case p.Kind == core.PaneShell && p.AgentID != "":
				if a.HistoryDir != "" {
					_ = a.Files.Remove(a.historyFile(p.ID))
				}
				a.apply(now, core.PromotePane{PaneID: p.ID})
			}
		}
	}
}

func (a *App) unpark(now time.Time, pane core.ID, s *session) {
	delete(a.parked, pane)
	a.sessions.put(pane, s)
	news := s.parkedNews
	s.parkedNews = nil
	for _, ev := range news {
		a.applyHook(now, ev)
	}
}
