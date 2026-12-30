package core

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

const DefaultCloseGrace = 10 * time.Second

const CloseNoticeKind = "close"

func (s Settings) CloseGraceFor() time.Duration {
	switch {
	case s.CloseGraceOff:
		return 0
	case s.CloseGrace > 0:
		return time.Duration(s.CloseGrace) * time.Second
	}
	return DefaultCloseGrace
}

type ExpireParked struct{ TabIDs []ID }

type UndoClose struct {
	TabIDs []ID
	Exited bool
}

type SetCloseSettings struct {
	Grace             int
	GraceOff          bool
	CleanExitKeepsTab bool
	InterruptWorking  bool
}

func (ExpireParked) isCommand()     {}
func (UndoClose) isCommand()        {}
func (SetCloseSettings) isCommand() {}

func (a *applier) setCloseSettings(c SetCloseSettings) error {
	if c.Grace < 0 {
		return ValidationError{"the close grace cannot be negative"}
	}
	st := &a.s.Settings
	st.CloseGrace, st.CloseGraceOff, st.CleanExitKeepsTab = c.Grace, c.GraceOff, c.CleanExitKeepsTab
	st.InterruptWorking = c.InterruptWorking
	a.emit(SettingsChanged{})
	return nil
}

type ParkedExpired struct{ PaneIDs []ID }

func (ParkedExpired) isEvent() {}

func (s *State) Parked() []RecentTab {
	var out []RecentTab
	for _, r := range s.Recent {
		if r.Closed && !r.ParkedUntil.IsZero() {
			out = append(out, r)
		}
	}
	return out
}

func (s *State) LastClosedTab() (RecentTab, bool) {
	for _, r := range s.Recent {
		if s.CanReopen(r) {
			return r, true
		}
	}
	return RecentTab{}, false
}

func (s *State) LastClosed() (tab RecentTab, r RemovedWorktree, removed, ok bool) {
	tab, okTab := s.LastClosedTab()
	list := s.Recoverable()
	if len(list) > 0 && (!okTab || list[0].At.After(tab.At)) {
		return RecentTab{}, list[0], true, true
	}
	return tab, RemovedWorktree{}, false, okTab
}

func (s *State) ParkedPanes() map[ID]bool {
	out := map[ID]bool{}
	for _, r := range s.Parked() {
		for _, id := range r.paneIDs() {
			out[id] = true
		}
	}
	for _, c := range s.ClosedSpaces {
		c.parkedPanes(out)
	}
	return out
}

func (s *State) TabOfPane(paneID ID) (Tab, bool) {
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		for i := range sp.Worktrees {
			wt := &sp.Worktrees[i]
			for i := range wt.Tabs {
				t := &wt.Tabs[i]
				for i := range t.Panes {
					p := &t.Panes[i]
					if p.ID == paneID {
						return *t, true
					}
				}
			}
		}
	}
	if t := s.terminalTabOfPane(paneID); t != nil {
		return *t, true
	}
	return Tab{}, false
}

func (s *State) parkedIn(m func(RecentTab) bool) []ID {
	var ids []ID
	for _, r := range s.Parked() {
		if m(r) {
			ids = append(ids, r.TabID)
		}
	}
	return ids
}

func (s *State) ParkedDue(now time.Time) []ID {
	var due []ID
	for _, r := range s.Parked() {
		if !now.Before(r.ParkedUntil) && !s.CloseHeld(r.TabID) {
			due = append(due, r.TabID)
		}
	}
	return due
}

func (s *State) CloseHeld(tabID ID) bool {
	return slices.ContainsFunc(s.Notices, func(n Notice) bool {
		return n.Kind == CloseNoticeKind && n.Held && slices.Contains(n.TabIDs, tabID)
	})
}

func (s *State) noticeHeld(id ID) bool {
	return id != "" && slices.ContainsFunc(s.Notices, func(n Notice) bool { return n.ID == id && n.Held })
}

func (a *applier) moveCloseDeadline(n Notice) {
	if n.Kind != CloseNoticeKind {
		return
	}
	for _, id := range n.TabIDs {
		if i := a.s.recentIndex(id); i >= 0 && !a.s.Recent[i].ParkedUntil.IsZero() {
			a.s.Recent[i].ParkedUntil = n.Until
		}
	}
	for i := range a.s.ClosedSpaces {
		if a.s.ClosedSpaces[i].Notice == n.ID && !a.s.ClosedSpaces[i].Final {
			a.s.ClosedSpaces[i].Until = n.Until
		}
	}
}

func (s *State) parked(tabID ID, now time.Time) bool {
	i := s.recentIndex(tabID)
	return i >= 0 && s.Recent[i].Closed && !s.Recent[i].ParkedUntil.IsZero() && (now.Before(s.Recent[i].ParkedUntil) || s.CloseHeld(tabID))
}

type closedTab struct {
	tab         Tab
	pane        bool
	agent       bool
	working     bool
	interrupted bool
	activity    string
	readers     []string
	moving      string
	moves       bool
	held        bool
	waited      []OutboxItem
}

func canPark(t Tab) bool {
	return Splittable(t.Kind())
}

const closeNowLabel = "Stop Now"

func (a *applier) closeBalloon(h TabHome, closed []closedTab, until time.Time, in int) {
	ids := make([]ID, 0, len(closed))
	for _, c := range closed {
		ids = append(ids, c.tab.ID)
	}
	hid := h.IsWindow() && len(h.Strip.Tabs) == 0
	n := Notice{
		Kind:       CloseNoticeKind,
		WorktreeID: h.ID(),
		TabIDs:     ids,
		Until:      until,
		Info:       true,
		Actions: []NoticeAction{
			{Label: "Undo", Cmd: UndoClose{TabIDs: ids}},
			{Label: closeNowLabel, Cmd: ExpireParked{TabIDs: ids}, Quiet: true},
		},
	}
	if len(closed) == 1 {
		c := closed[0]
		n.Title = "Closed " + c.tab.Title
		n.Body = h.DisplayName()
		switch {
		case c.moves:
			n.Body += " · " + c.moving
			n.Actions = n.Actions[:1]
		case c.moving != "":
			n.Body += " · " + c.moving
		case c.held:
			n.Body += " · it hadn't started yet"
			n.Actions = n.Actions[:1]
		case c.interrupted && c.activity != "":
			n.Body += " · was " + lowerFirst(c.activity) + ", interrupted"
		case c.interrupted:
			n.Body += " · was working, interrupted"
		case c.working && c.activity != "":
			n.Body += " · " + lowerFirst(c.activity) + ", still working"
		case c.working:
			n.Body += " · still working"
		default:
			n.Body += " · still running"
		}
		if len(c.readers) > 0 {
			n.Body += " · " + strings.Join(c.readers, ", ") + " can no longer read its output"
		}
		if hid {
			n.Title += " and hid the Terminal window"
			n.Body = a.s.terminalReopenLine()
		}
	} else {
		n.Actions[0].Label = "Undo all"
		n.Title = fmt.Sprintf("Closed %d tabs", len(closed))
		agents, interrupted, working, shells := 0, 0, 0, 0
		for _, c := range closed {
			if c.agent {
				agents++
				switch {
				case c.interrupted:
					interrupted++
				case c.working:
					working++
				}
			} else {
				shells++
			}
		}
		var parts []string
		if agents > 0 {
			s := fmt.Sprintf("%d %s", agents, plural(agents, "agent"))
			if interrupted > 0 {
				s += fmt.Sprintf(" (%d interrupted)", interrupted)
			}
			if working > 0 {
				s += fmt.Sprintf(" (%d still working)", working)
			}
			parts = append(parts, s)
		}
		if shells > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", shells, plural(shells, "shell")))
		}
		where := h.DisplayName()
		if in > 1 {
			n.Title += fmt.Sprintf(" in %d worktrees", in)
			where = fmt.Sprintf("%d worktrees", in)
		}
		n.Body = strings.Join(parts, ", ") + " · " + where + " · still running"
		for _, c := range closed {
			if c.moving != "" {
				n.Body += " · " + c.moving
			}
		}
		if hid {
			n.Title += " and hid the Terminal window"
			n.Body = strings.Join(parts, ", ") + " · " + a.s.terminalReopenLine()
		}
	}
	var waited []OutboxItem
	for _, c := range closed {
		waited = append(waited, c.waited...)
	}
	what := "the tab"
	if len(closed) == 1 && closed[0].pane {
		what = "the pane"
	}
	for _, says := range closedSays(waited, "went with "+what) {
		n.Body += " · " + says
	}
	n.ID = a.s.newID("notice")
	a.s.Notices = append(a.s.Notices, n)
	a.emit(NoticesChanged{})
}

func plural(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

func (a *applier) forgetInBalloons(tabIDs []ID) {
	changed := false
	kept := a.s.Notices[:0:0]
	for _, n := range a.s.Notices {
		if n.Kind != CloseNoticeKind {
			kept = append(kept, n)
			continue
		}
		rest := slices.DeleteFunc(slices.Clone(n.TabIDs), func(id ID) bool { return slices.Contains(tabIDs, id) })
		if len(rest) == len(n.TabIDs) {
			kept = append(kept, n)
			continue
		}
		changed = true
		if len(rest) == 0 {
			continue
		}
		n.TabIDs = rest
		if exitUndo(n) {
			n.Actions = []NoticeAction{{Label: n.Actions[0].Label, Cmd: UndoClose{TabIDs: rest, Exited: true}}}
			kept = append(kept, n)
			continue
		}
		n.Actions = []NoticeAction{
			{Label: n.Actions[0].Label, Cmd: UndoClose{TabIDs: rest}},
			{Label: closeNowLabel, Cmd: ExpireParked{TabIDs: rest}, Quiet: true},
		}
		kept = append(kept, n)
	}
	a.s.Notices = kept
	if changed {
		a.emit(NoticesChanged{})
	}
}

func (a *applier) expireParked(c ExpireParked) error {
	var panes []ID
	for _, id := range c.TabIDs {
		i := a.s.recentIndex(id)
		if i < 0 || a.s.Recent[i].ParkedUntil.IsZero() {
			continue
		}
		panes = append(panes, a.s.Recent[i].paneIDs()...)
		a.s.Recent[i].ParkedUntil = time.Time{}
		a.s.Recent[i].Agents = nil
	}
	a.forgetInBalloons(c.TabIDs)
	if len(panes) > 0 {
		a.trimRecent()
		a.emit(ParkedExpired{PaneIDs: panes})
	}
	return nil
}

func (a *applier) undoClose(c UndoClose) error {
	var entries []RecentTab
	for _, id := range c.TabIDs {
		if i := a.s.recentIndex(id); i >= 0 && (a.s.parked(id, a.now) || c.Exited && a.s.CanReopen(a.s.Recent[i])) {
			entries = append(entries, a.s.Recent[i])
		}
	}
	slices.SortStableFunc(entries, func(x, y RecentTab) int { return x.Index - y.Index })
	for _, e := range entries {
		if err := a.reopenTab(ReopenTab{ID: e.TabID}); err != nil {
			return err
		}
	}
	return nil
}
