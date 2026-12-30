package app

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

func startsByItsLook(p core.Pane) bool {
	return p.Kind == core.PaneShell || p.Kind == core.PaneLogs
}

func waitsForRetry(p core.Pane) bool {
	return startsByItsLook(p) && p.StartError != "" && !p.StartErrorWaits
}

func (a *App) lookDidntStart(paneID core.ID, err error) {
	p, ok := a.anyPane(paneID)
	if !ok || !startsByItsLook(p) {
		return
	}
	why := strings.TrimSuffix(said.Cut(said.Of(err), helperWhyMax), ".") + "."
	words, runs := "Shell didn't start: "+why, false
	switch {
	case p.Kind == core.PaneLogs:
		words = "Logs didn't start: " + why
	case p.HelperTerm != "" || p.RemEnvTerm != "":
		words, runs = "The shell may still run. Its screen didn't open: "+why, true
	}
	a.apply(a.now(), core.SetPaneStart{PaneID: paneID, Error: words, Attach: runs, At: a.now()})
	if a.OnOutput != nil {
		a.OnOutput()
	}
}

func (a *App) looksAgain(paneID core.ID) {
	if p, ok := a.anyPane(paneID); ok && waitsForRetry(p) {
		a.apply(a.now(), core.SetPaneStart{PaneID: paneID, At: a.now()})
	}
}
