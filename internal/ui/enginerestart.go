package ui

import (
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) pollRestartEngine() {
	if u.dialog.kind == uiview.DialogConfirm && u.dialog.restartEngine != "" {
		f, ok := u.state.Engine(u.dialog.restartEngine)
		if !ok || f.Silent == nil || f.Silent.Quitting || f.Down() {
			u.CloseDialog()
		}
	}
	for _, f := range u.state.Engines {
		if f.Silent == nil || !f.Silent.Asking {
			continue
		}
		u.sink.Push(core.AskRestartEngine{Key: f.Key})
		if u.dialog.kind != uiview.DialogNone {
			return
		}
		u.OpenConfirm(RestartEngineQuestion(u.state, f))
		u.dialog.restartEngine = f.Key
		return
	}
}

func RestartEngineQuestion(s *core.State, f core.EngineFact) uiview.ConfirmSpec {
	agents, shells := s.EngineSilentWaiting(f)
	return uiview.ConfirmSpec{
		Title:    core.RestartEngineTitle(f, agents, shells),
		Message:  core.RestartEngineMessage(f),
		Action:   core.RestartEngineLabel(f, agents, shells),
		Cmd:      core.RestartEngine{Key: f.Key},
		Restores: true,
	}
}

func (u *UI) tabSilentEngineNote(gtx layout.Context, tab core.Tab) layout.Dimensions {
	if len(tab.Panes) == 0 {
		return layout.Dimensions{}
	}
	pane := tab.Active()
	f, ok := u.state.EngineSilentOfPane(pane.ID)
	if !ok {
		return layout.Dimensions{}
	}
	return layout.Inset{Left: 6}.Layout(gtx, kit.LabelledBox("tab-silent-engine:"+string(pane.ID),
		u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, core.EngineTabNote(f)).Layout))
}
