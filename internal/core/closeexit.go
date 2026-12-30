package core

import (
	"fmt"
	"time"
)

type exited struct {
	prog   string
	waited []OutboxItem
	went   func()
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
	a.exit = nil
	if e == nil {
		return
	}
	if a.s.recentIndex(tabID) < 0 {
		if e.went != nil {
			e.went()
		}
		return
	}
	went, gone := "", "are gone"
	if _, _, rest := closeParts(e.waited); len(rest) == 1 {
		gone = "is gone"
	}
	for _, w := range closedSays(e.waited, gone) {
		went += " · " + w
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
		n.Went += went
		n.Body += n.Went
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
		Body:       h.DisplayName() + " · " + e.prog + " exited" + went,
		Went:       went,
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
