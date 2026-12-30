package core

import (
	"fmt"
	"slices"
	"time"
)

type ForwardTyped struct {
	PaneID   ID
	Port     int
	Address  string
	MacPort  int
	Sentence string
}

type ForwardTypedRequested ForwardTyped

type TypedPortForwarded struct {
	PaneID   ID
	Port     int
	At       string
	Sentence string
}

type TypedPortRefused struct {
	PaneID ID
	Port   int
	Why    string
}

type StopForwarding struct {
	PaneID ID
	Port   int
}

type StopForwardingRequested StopForwarding

type UndoRename struct {
	Of         ID
	Name       string
	ByHand     bool
	Pane       ID
	PaneName   string
	PaneByHand bool
	Earlier    []string
}

func (ForwardTyped) isCommand()          {}
func (TypedPortForwarded) isCommand()    {}
func (TypedPortRefused) isCommand()      {}
func (StopForwarding) isCommand()        {}
func (UndoRename) isCommand()            {}
func (ForwardTypedRequested) isEvent()   {}
func (StopForwardingRequested) isEvent() {}

func (a *applier) applyTypedAction(cmd Command) error {
	switch c := cmd.(type) {
	case ForwardTyped:
		if _, _, _, ok := a.s.Pane(c.PaneID); !ok {
			return NotFoundError{"pane", c.PaneID}
		}
		if !validPort(c.Port) || !validPort(c.MacPort) {
			return ValidationError{"A port is a number from 1 to 65535"}
		}
		a.emit(ForwardTypedRequested(c))
		return nil
	case TypedPortForwarded:
		stop := []Command{StopForwarding{PaneID: c.PaneID, Port: c.Port}}
		a.typedNotice(Notice{
			Title:   fmt.Sprintf("%s's port %d is on %s", a.s.worktreeOfPane(c.PaneID), c.Port, c.At),
			Actions: wayBack("Stop", c.Sentence, stop),
		})
		return nil
	case TypedPortRefused:
		return a.apply(AddNotice{Notice: Notice{
			Title: fmt.Sprintf("%s's port %d isn't forwarded", a.s.worktreeOfPane(c.PaneID), c.Port), Body: c.Why}})
	case StopForwarding:
		a.emit(StopForwardingRequested(c))
		return nil
	case UndoRename:
		return a.undoRename(c)
	}
	return ErrUnknownCommand
}

func (s *State) worktreeOfPane(id ID) string {
	if _, wt, _, ok := s.Pane(id); ok {
		return wt.DisplayName()
	}
	return "this tab"
}

func (a *applier) undoRename(c UndoRename) error {
	if sp, wt := a.s.worktree(c.Of); wt != nil {
		if why := WorktreeNameTaken(*sp, wt.ID, c.Name); why != "" {
			return ValidationError{why}
		}
		wt.Name, wt.NamedByHand, wt.Earlier = c.Name, c.ByHand, c.Earlier
		a.emit(Renamed{c.Of})
		return nil
	}
	pane := c.Pane
	if _, t := a.s.tabHome(c.Of); t != nil {
		t.Title, t.Renamed = c.Name, c.ByHand
	} else if c.Of != pane {
		return NotFoundError{"tab", c.Of}
	}
	if _, t := a.s.paneHome(pane); t != nil {
		p := t.pane(pane)
		p.Name, p.Renamed = c.PaneName, c.PaneByHand
	}
	a.emit(Renamed{c.Of})
	return nil
}

func (s *State) undoRenameOf(cmd Command) UndoRename {
	tabUndo := func(t *Tab) UndoRename {
		u := UndoRename{Of: t.ID, Name: t.Title, ByHand: t.Renamed}
		if len(t.Panes) == 1 {
			p := &t.Panes[0]
			u.Pane, u.PaneName, u.PaneByHand = p.ID, p.Name, p.Renamed
		}
		return u
	}
	switch c := cmd.(type) {
	case RenameWorktree:
		if _, wt := s.worktree(c.ID); wt != nil {
			return UndoRename{Of: wt.ID, Name: wt.Name, ByHand: wt.NamedByHand, Earlier: slices.Clone(wt.Earlier)}
		}
	case RenameTab:
		if _, t := s.tabHome(c.ID); t != nil {
			return tabUndo(t)
		}
	case RenamePane:
		if _, t := s.paneHome(c.ID); t != nil && len(t.Panes) == 1 {
			return tabUndo(t)
		} else if t != nil {
			p := t.pane(c.ID)
			return UndoRename{Of: p.ID, Pane: p.ID, PaneName: p.Name, PaneByHand: p.Renamed}
		}
	}
	return UndoRename{}
}

type typedDone struct {
	said, back string
	undo       []Command
}

func wayBack(label, sentence string, undo []Command) []NoticeAction {
	return []NoticeAction{
		{Label: label, Cmd: UndoTyped{Sentence: sentence, Cmds: undo}},
		{Label: "Not what I meant", Quiet: true, Cmd: UndoTyped{Sentence: sentence, Cmds: undo, Misread: true}},
	}
}

func (a *applier) runTypedAction(cmd Command) (done typedDone, ok bool, err error) {
	switch c := cmd.(type) {
	case RestartAgents:
		if err := a.apply(c); err != nil {
			return done, true, err
		}
		a.s.Notices = slices.DeleteFunc(a.s.Notices, func(n Notice) bool { return n.Kind == RestartNoticeKind })
		n, in := a.s.agentsIn(c.PaneIDs)
		done.said = "Restarted " + n + in
	case SleepAgents:
		awake := a.s.panesAsleep(c.PaneIDs, false)
		if err := a.apply(c); err != nil {
			return done, true, err
		}
		n, in := a.s.agentsIn(awake)
		done = typedDone{said: "Put " + n + " to sleep" + in, back: "Wake Up", undo: []Command{WakeAgents{PaneIDs: awake}}}
	case WakeAgents:
		asleep := a.s.panesAsleep(c.PaneIDs, true)
		if err := a.apply(c); err != nil {
			return done, true, err
		}
		woke := a.s.panesAsleep(asleep, false)
		n, in := a.s.agentsIn(woke)
		done = typedDone{said: "Woke " + n + in, back: "Put to Sleep"}
		for _, id := range woke {
			done.undo = append(done.undo, SleepAgents{PaneIDs: []ID{id}})
		}
	case MuteNotifications:
		st := a.s.Settings
		if err := a.apply(c); err != nil {
			return done, true, err
		}
		if a.s.Settings.Muted(a.now) {
			done = typedDone{said: "Notifications muted " + a.s.Settings.MutedUntilWords(a.now), back: "Unmute", undo: []Command{MuteNotifications{}}}
			break
		}
		done.said = "Notifications unmuted"
		if st.Muted(a.now) {
			done.back, done.undo = "Undo", []Command{MuteNotifications{Until: st.MutedUntil, NoEnd: st.MuteNoEnd}}
		}
	case SetBudget:
		undo := a.s.undoOf(c.Owner)
		c.Quiet = true
		if err := a.apply(c); err != nil {
			return done, true, err
		}
		done = typedDone{said: fmt.Sprintf("%s's budget is %d%% of the week", a.s.budgetOwnerName(c.Owner), c.Percent), back: "Undo", undo: []Command{undo}}
	case RenameWorktree, RenameTab, RenamePane:
		undo, was, name := a.s.undoRenameOf(c), "", ""
		switch c := c.(type) {
		case RenameWorktree:
			if _, wt := a.s.worktree(c.ID); wt != nil {
				was = wt.DisplayName()
			}
			name = c.Name
		case RenameTab:
			was, name = undo.Name, c.Title
		case RenamePane:
			was, name = undo.PaneName, c.Name
			if was == "" {
				was = a.s.agentTitle(a.s.agentByPane(c.ID))
			}
		}
		if err := a.apply(cmd); err != nil {
			return done, true, err
		}
		done = typedDone{said: "Renamed " + was + " to " + name, back: "Undo", undo: []Command{undo}}
	default:
		return done, false, nil
	}
	return done, true, nil
}

func (s *State) panesAsleep(ids []ID, asleep bool) []ID {
	var out []ID
	for _, id := range ids {
		if ag := s.agentByPane(id); ag != nil && ag.Asleep == asleep && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

func (s *State) agentsIn(ids []ID) (n, in string) {
	name := ""
	for i, id := range ids {
		sp, _, _, ok := s.Pane(id)
		if !ok || i > 0 && sp.Name != name {
			return agentsCount(len(ids)), ""
		}
		name = sp.Name
	}
	if name != "" {
		in = " in " + name
	}
	return agentsCount(len(ids)), in
}

func (st Settings) MutedUntilWords(now time.Time) string {
	if st.MuteNoEnd {
		return "until you turn it back on"
	}
	end := st.MutedUntil.Local()
	day := func(t time.Time) time.Time {
		y, m, d := t.Local().Date()
		return time.Date(y, m, d, 0, 0, 0, 0, time.Local)
	}
	switch {
	case day(end).Equal(day(now)):
		return "until " + end.Format("15:04")
	case day(end).Equal(day(day(now).Add(36 * time.Hour))):
		return "until tomorrow, " + end.Format("15:04")
	}
	return "until " + end.Format("2 January, 15:04")
}
