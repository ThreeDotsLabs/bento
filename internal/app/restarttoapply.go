package app

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/semver"
)

func (a *App) noteStartedUnder(pane core.ID, v semver.Version) {
	a.post(func() { _ = a.Dispatch(a.now(), core.SetPaneStartedUnder{PaneID: pane, Version: v}) })
}

func (a *App) noteStarted(now time.Time, pane core.ID) {
	a.apply(now, core.SetPaneStartedUnder{PaneID: pane})
}

func (a *App) noteStartedLater(pane core.ID) {
	a.post(func() { a.noteStarted(a.now(), pane) })
}
