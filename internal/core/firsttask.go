package core

type FirstSheet string

const (
	FirstSheetAdded   FirstSheet = "added"
	FirstSheetCommand FirstSheet = "command"
)

type FirstSheetDone struct{ SpaceID ID }

func (FirstSheetDone) isCommand() {}

type KeepSpaceAgent struct {
	SpaceID ID
	Word    string
}

func (KeepSpaceAgent) isCommand() {}

type FirstTaskStarted struct{ Link bool }

func (FirstTaskStarted) isEvent() {}

func NewInstallState() *State {
	s := NewState()
	s.Settings.FirstTaskLines = true
	s.Settings.AgentTabUnopened = true
	return s
}

func (a *applier) firstSheetDone(c FirstSheetDone) error {
	sp := a.s.space(c.SpaceID)
	if sp == nil {
		return NotFoundError{"space", c.SpaceID}
	}
	if sp.FirstSheet == "" {
		return nil
	}
	sp.FirstSheet = ""
	return nil
}

func (a *applier) agentCame(space ID) {
	if sp := a.s.space(space); sp != nil {
		sp.FirstSheet = ""
	}
}

func (a *applier) keepSpaceAgent(c KeepSpaceAgent) error {
	sp := a.s.space(c.SpaceID)
	if sp == nil {
		return NotFoundError{"space", c.SpaceID}
	}
	a.emit(SpaceConfigSaveRequested{Path: sp.Path, Command: c.Word, CommandOnly: true})
	return nil
}

func (a *applier) firstTaskStarted(c NewWorktree) {
	if !a.s.Settings.FirstTaskLines {
		return
	}
	a.s.Settings.FirstTaskLines = false
	a.emit(FirstTaskStarted{Link: c.Issue != "" || c.PullRequest > 0})
}

func (a *applier) firstTurnFinished(ag *Agent) {
	sp, _ := a.s.worktree(ag.WorktreeID)
	if sp == nil || !sp.Starters {
		return
	}
	sp.Starters = false
}
