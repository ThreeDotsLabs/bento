package core

import "strings"

const PaneRun PaneKind = "run"

type SetSpaceRun struct {
	SpaceID  ID
	Command  string
	Mine     bool
	FromFile bool
	Project  bool
}

type Run struct{ WorktreeID ID }

type StopRun struct{ WorktreeID ID }

func (SetSpaceRun) isCommand() {}
func (Run) isCommand()         {}
func (StopRun) isCommand()     {}

type SpaceRunChanged struct {
	SpaceID ID
	Command string
	Project bool
}

type RunRequested struct {
	WorktreeID ID
	PaneID     ID
}

type RunStopRequested struct{ PaneID ID }

func (SpaceRunChanged) isEvent()  {}
func (RunRequested) isEvent()     {}
func (RunStopRequested) isEvent() {}

const NoRunCommand = "this space has no run command: set one in Space Settings › Agent"

func RunTabOf(wt *Worktree) *Tab {
	for i := range wt.Tabs {
		t := &wt.Tabs[i]
		if t.Kind() == PaneRun {
			return t
		}
	}
	return nil
}

func (a *applier) applyRun(cmd Command) error {
	switch c := cmd.(type) {
	case SetSpaceRun:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		command := strings.TrimSpace(c.Command)
		if sp.Run == command && sp.RunMine == c.Mine {
			a.same = true
			return nil
		}
		sp.Run, sp.RunMine = command, c.Mine
		if !c.FromFile {
			a.emit(SpaceRunChanged{SpaceID: sp.ID, Command: command, Project: c.Project})
		}
		return nil
	case Run:
		sp, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if wt.Removing {
			return ValidationError{"the worktree is being removed"}
		}
		if wt.Gone {
			return ValidationError{goneWhy}
		}
		if sp.Run == "" {
			return ValidationError{NoRunCommand}
		}
		if t := RunTabOf(wt); t != nil {
			p := t.only()
			p.Command = sp.Run
			t.Title, t.Renamed = sp.Run, false
			a.setSelection(sp.ID, wt.ID, t.ID)
			a.emit(RunRequested{WorktreeID: wt.ID, PaneID: p.ID})
			return nil
		}
		a.addTab(a.s.homeOf(wt), Tab{ID: a.s.newID("tab"), Title: sp.Run, Renamed: true}, PaneRun, sp.Run, "")
		return nil
	case StopRun:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		t := RunTabOf(wt)
		if t == nil {
			return ValidationError{"nothing is running here"}
		}
		a.emit(RunStopRequested{PaneID: t.only().ID})
		return nil
	}
	return ErrUnknownCommand
}
