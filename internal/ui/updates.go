package ui

import (
	"fmt"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/adapters/selfupdate"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type UpdateSource interface {
	Snapshot() selfupdate.Status
	Start()
	StartBuild()
	Cancel()
}

type updateView struct {
	source         UpdateSource
	button, cancel widget.Clickable
	lastError      string
	restart        func()
}

func (u *UI) SetUpdates(source UpdateSource) { u.updates.source = source }

func (u *UI) SetUpdateRestart(restart func()) { u.updates.restart = restart }

func (u *UI) updateButton(gtx layout.Context) layout.Dimensions {
	v := &u.updates
	if v.source == nil {
		return layout.Dimensions{}
	}
	s := v.source.Snapshot()
	if s.Error != "" && s.Error != v.lastError {
		u.sink.Push(core.AddNotice{Notice: core.Notice{Title: "App update failed", Body: s.Error}})
	}
	v.lastError = s.Error
	var w layout.Widget
	switch {
	case s.Busy:
		w = func(gtx layout.Context) layout.Dimensions { return u.updateProgress(gtx, s) }
	case s.Ready:
		if v.button.Clicked(gtx) {
			u.RestartToUpdate()
		}
		w = func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, &v.button, "btn:app-update", "Restart to Update", true)
		}
	case s.Available || s.Error != "":
		label := "Update"
		if s.Error != "" {
			label = "Retry Update"
			if s.Build {
				label = "Retry Build"
			}
		}
		if v.button.Clicked(gtx) {
			if s.Build {
				v.source.StartBuild()
			} else {
				v.source.Start()
			}
		}
		w = func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, &v.button, "btn:app-update", label, false)
		}
	default:
		return layout.Dimensions{}
	}
	return layout.Inset{Right: theme.PadSmall}.Layout(gtx, w)
}

func (u *UI) updateProgress(gtx layout.Context, s selfupdate.Status) layout.Dimensions {
	v := &u.updates
	if v.cancel.Clicked(gtx) && !s.Cancelling {
		v.source.Cancel()
	}
	stage := s.Stage
	if s.Cancelling {
		stage = "Cancelling"
	}
	if !s.Since.IsZero() {
		stage += " · " + elapsedText(gtx.Now.Sub(s.Since))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(u.Area("btn:app-update", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.Spinner(theme.TextDim)),
				kit.Hspace(6),
				layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSize, theme.TextDim, stage).Layout),
			)
		})),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if s.Cancelling {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.Link(gtx, &v.cancel, "btn:app-update-cancel", "Cancel")
			})
		}),
	)
}

func elapsedText(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%d s", int(max(d, 0).Seconds()))
	}
	return settingsview.ClockText(d)
}

func (u *UI) RestartToUpdate() {
	v := &u.updates
	if v.restart == nil || v.source == nil || !v.source.Snapshot().Ready {
		return
	}
	if u.dialog.kind != uiview.DialogNone {
		u.sink.Push(core.AddNotice{Notice: core.Notice{Title: "The update is ready", Body: "Answer the open dialog first, then Restart to Update.", Info: true}})
		return
	}
	var rows []uiview.ConfirmRow
	now := time.Now()
	for _, ag := range u.state.Agents {
		if ag.Status != core.Working {
			continue
		}
		rows = append(rows, uiview.ConfirmRow{Id: string(ag.ID), Kind: u.brokenAgentName(ag), Name: u.brokenAgentPlace(ag), What: u.ActivityText(ag, now), Prose: true})
	}
	if len(rows) == 0 {
		v.restart()
		return
	}
	u.OpenConfirm(uiview.ConfirmSpec{
		Title:   "Restart to update?",
		Message: restartCost(len(rows)),
		Rows:    rows,
		Action:  "Restart",
		Safe:    true,
		Do:      v.restart,
	})
}
