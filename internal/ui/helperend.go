package ui

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) pollEndHelper() {
	hs := u.state.HelperSilent
	if u.dialog.kind == uiview.DialogConfirm && u.dialog.endHelper && (hs == nil || hs.Ending) {
		u.CloseDialog()
	}
	if hs == nil || !hs.Asking {
		return
	}
	u.sink.Push(core.AskEndHelper{})
	if u.dialog.kind != uiview.DialogNone {
		return
	}
	u.OpenConfirm(EndHelperQuestion(u.state))
	u.dialog.endHelper = true
}

func EndHelperQuestion(s *core.State) uiview.ConfirmSpec {
	var rows []uiview.ConfirmRow
	working := 0
	agents := s.KeptAgents()
	for _, ag := range agents {
		what := "idle"
		switch ag.Status {
		case core.Working:
			what, working = "working", working+1
		case core.Blocked:
			what, working = "waiting for you", working+1
		case core.Done:
			what = "done"
		}
		name := s.AgentTitle(ag.ID)
		if wt, ok := s.Worktree(ag.WorktreeID); ok {
			name += " in " + wt.DisplayName()
		}
		rows = append(rows, uiview.ConfirmRow{Id: string(ag.ID), Name: name, What: what})
	}
	n, shells := s.HelperKeeps()
	return uiview.ConfirmSpec{
		Title:   core.EndHelperTitle(n, shells),
		Message: core.EndHelperMessage(n, shells, working, s.Settings.AfterRestart),
		List:    rows,
		Action:  core.EndHelperLabel(n, shells),
		Cmd:     core.EndHelper{},
	}
}
