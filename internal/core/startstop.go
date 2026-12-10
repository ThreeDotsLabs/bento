package core

import "time"

type StopCause string

const (
	CauseSetting StopCause = "space setting"
	CauseMac     StopCause = "this Mac"
	CauseNetwork StopCause = "network"
	CauseOther   StopCause = "other"
)

type StartStop struct {
	Step              string
	Cause             StopCause
	Title, Say        string
	Setting           *StopSetting
	Fixes             []StopFix
	Read              string
	Fixing, FixFailed string
	FixingSince       time.Time
}

type StopSetting struct {
	Key, Value, Label string
	Side              ChangeSide
}

type StopFixKind string

const (
	FixSet    StopFixKind = "set"
	FixFreeze StopFixKind = "freeze"
	FixOpen   StopFixKind = "open"
)

type StopFix struct {
	Kind          StopFixKind
	Label         string
	Key, Value    string
	Tool, Backend string
}

func (st *StartStop) StopsOn(key string) bool {
	return st != nil && st.Setting != nil && st.Setting.Key == key
}

func (s *State) SetBy(space ID, key string) (SettingsChange, bool) {
	for i := len(s.SettingsHistory) - 1; i >= 0; i-- {
		if c := s.SettingsHistory[i]; c.SpaceID == space && c.Key == key {
			return c, true
		}
	}
	return SettingsChange{}, false
}

func (s ChangeSide) FileOf() string {
	if s == SideYou {
		return ".bento/space.local.yml"
	}
	return ".bento/space.yml"
}

func (s *State) SetWords(space ID, st StopSetting, now time.Time) string {
	out := "Set in " + st.Side.FileOf()
	if st.Side == SideTeam {
		out += " (the team's file)"
	}
	c, ok := s.SetBy(space, st.Key)
	if !ok {
		return out
	}
	who := changedBy(c)
	if c.By == SetByAgent || c.By == SetByConcierge {
		who += ", approved by you"
	}
	return out + " by " + who + ", " + DayAndTime(c.At, now)
}

func DayAndTime(at, now time.Time) string {
	at = at.In(now.Location())
	y, m, d := now.Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	clock := at.Format("15:04")
	switch {
	case !at.Before(today):
		return "today at " + clock
	case !at.Before(today.AddDate(0, 0, -1)):
		return "yesterday at " + clock
	}
	return "on " + at.Format("2 Jan") + " at " + clock
}

type FixStop struct {
	PaneID ID
	Fix    int
}

type EndStopFix struct {
	PaneID ID
	Failed string
}

type UndoStopFix struct {
	SpaceID ID
	Tool    string
	Had     bool
	Spec    string
	Frozen  *FrozenTool
}

type StopFixRequested struct {
	PaneID, SpaceID ID
	Fix             StopFix
}

type StopFixUndoRequested struct{ Undo UndoStopFix }

func (FixStop) isCommand()     {}
func (EndStopFix) isCommand()  {}
func (UndoStopFix) isCommand() {}

func (StopFixRequested) isEvent()     {}
func (StopFixUndoRequested) isEvent() {}

func (a *applier) applyStartStop(cmd Command) error {
	switch c := cmd.(type) {
	case FixStop:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		st := p.Sandbox.Stop
		if p.Sandbox.Phase != PhaseBlocked || st == nil || c.Fix < 0 || c.Fix >= len(st.Fixes) {
			return ValidationError{"this start has no such fix"}
		}
		if st.Fixing != "" {
			return nil
		}
		fix := st.Fixes[c.Fix]
		if fix.Kind == FixOpen {
			return ValidationError{"that fix is made on its page of Settings"}
		}
		sp, _, _, ok := a.s.Pane(c.PaneID)
		if !ok {
			return NotFoundError{"pane", c.PaneID}
		}
		next := *st
		next.Fixing, next.FixFailed, next.FixingSince = fix.Label, "", a.now
		p.Sandbox.Stop = &next
		a.emit(PaneSandboxChanged{c.PaneID})
		a.emit(StopFixRequested{PaneID: c.PaneID, SpaceID: sp.ID, Fix: fix})
		return nil
	case EndStopFix:
		p := a.s.pane(c.PaneID)
		if p == nil || p.Sandbox.Stop == nil {
			return nil
		}
		next := *p.Sandbox.Stop
		next.Fixing, next.FixFailed, next.FixingSince = "", c.Failed, time.Time{}
		p.Sandbox.Stop = &next
		a.emit(PaneSandboxChanged{c.PaneID})
		return nil
	case UndoStopFix:
		if a.s.space(c.SpaceID) == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		a.emit(StopFixUndoRequested{Undo: c})
		return nil
	}
	return ErrUnknownCommand
}

func (s *State) StoppedOnSettings(space ID) []ID {
	var out []ID
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		if sp.ID != space {
			continue
		}
		for j := range sp.Worktrees {
			tabs := sp.Worktrees[j].Tabs
			for t := range tabs {
				tab := &tabs[t]
				for k := range tab.Panes {
					p := &tab.Panes[k]
					if st := p.Sandbox.Stop; p.Sandbox.Phase == PhaseBlocked && st != nil && st.Setting != nil {
						out = append(out, p.ID)
					}
				}
			}
		}
	}
	return out
}

const (
	ToolUpdatesAfterWait = "after-3-days"
	ToolUpdatesAtOnce    = "at-once"
)
