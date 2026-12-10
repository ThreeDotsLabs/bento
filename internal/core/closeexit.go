package core

import (
	"fmt"
	"time"
)

type exited struct {
	prog string
}

func (a *applier) exitedOf(c ClosePane) *exited {
	if !c.Exited {
		return nil
	}
	p := a.s.pane(c.PaneID)
	ag := a.s.agentByPane(c.PaneID)
	if p == nil || ag == nil || p.Kind != PaneAgent || !p.Saved {
		return nil
	}
	return &exited{prog: AgentKindOfName(ag.Name).Name()}
}

const exitTogether = time.Second

func (a *applier) exitBalloon(h TabHome, tabID ID, e *exited) {
	if e == nil || a.s.recentIndex(tabID) < 0 {
		return
	}
	until := a.now.Add(DefaultCloseGrace)
	for i := range a.s.Notices {
		n := &a.s.Notices[i]
		if n.Kind != CloseNoticeKind || !exitUndo(*n) || n.WorktreeID != h.ID() || n.Held || until.Sub(n.Until) > exitTogether {
			continue
		}
		n.TabIDs = append(n.TabIDs, tabID)
		n.Title = fmt.Sprintf("Closed %d tabs", len(n.TabIDs))
		n.Body = fmt.Sprintf("%d agents exited · %s", len(n.TabIDs), h.DisplayName())
		n.Actions = []NoticeAction{{Label: "Undo all", Cmd: UndoClose{TabIDs: n.TabIDs, Exited: true}}}
		n.Until = until
		a.emit(NoticesChanged{})
		return
	}
	i := a.s.recentIndex(tabID)
	a.s.Notices = append(a.s.Notices, Notice{
		ID:         a.s.newID("notice"),
		Kind:       CloseNoticeKind,
		WorktreeID: h.ID(),
		TabIDs:     []ID{tabID},
		Until:      until,
		Info:       true,
		Title:      "Closed " + a.s.Recent[i].Title,
		Body:       h.DisplayName() + " · " + e.prog + " exited",
		Actions:    []NoticeAction{{Label: "Undo", Cmd: UndoClose{TabIDs: []ID{tabID}, Exited: true}}},
	})
	a.emit(NoticesChanged{})
}

func exitUndo(n Notice) bool {
	if len(n.Actions) == 0 {
		return false
	}
	u, ok := n.Actions[0].Cmd.(UndoClose)
	return ok && u.Exited
}
