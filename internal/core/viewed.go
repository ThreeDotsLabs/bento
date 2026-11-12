package core

import "maps"

type ViewedSync struct {
	PR     int               `json:"pr"`
	States map[string]string `json:"states,omitempty"`
}

type SyncViewed struct {
	WorktreeID ID
	PR         int
	States     map[string]string
}

type SetViewedSync struct{ On bool }

func (SyncViewed) isCommand()    {}
func (SetViewedSync) isCommand() {}

func (s Settings) ViewedSyncOn() bool { return !s.ViewedSyncOff }

func (a *applier) applyViewed(cmd Command) error {
	switch c := cmd.(type) {
	case SyncViewed:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if c.PR <= 0 {
			wt.Review.Viewed = nil
		} else {
			wt.Review.Viewed = &ViewedSync{PR: c.PR, States: maps.Clone(c.States)}
		}
		a.emit(ReviewChanged{wt.ID})
		return nil
	case SetViewedSync:
		if a.s.Settings.ViewedSyncOff == !c.On {
			return nil
		}
		a.s.Settings.ViewedSyncOff = !c.On
		a.emit(SettingsChanged{})
		return nil
	}
	return ErrUnknownCommand
}
