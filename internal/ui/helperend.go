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
		what := stopIdle
		switch ag.Status {
		case core.Working:
			what, working = stopWorking, working+1
		case core.Blocked:
			what, working = stopWaiting, working+1
		case core.Done:
			what = stopDone
		}
		name := s.AgentTitle(ag.ID)
		if wt, ok := s.Worktree(ag.WorktreeID); ok {
			name += " in " + wt.DisplayName()
		}
		rows = append(rows, uiview.ConfirmRow{Id: string(ag.ID), Name: name, What: what, Prose: true})
	}
	n, shells := s.HelperKeeps()
	cols, rows := stopRows(rows, 0, 0)
	return uiview.ConfirmSpec{
		Title:   core.EndHelperTitle(n, shells),
		Message: core.EndHelperMessage(n, shells, working, s.Settings.AfterRestart),
		Cols:    cols,
		Rows:    rows,
		Action:  core.EndHelperLabel(n, shells),
		Cmd:     core.EndHelper{},
	}
}
