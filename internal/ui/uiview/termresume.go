package uiview

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const StartQuietFor = time.Second

func StartActive(pane core.Pane) bool {
	if pane.Kind != core.PaneAgent || !pane.Starting.Active() || pane.StartError != "" {
		return false
	}
	switch pane.Sandbox.Phase {
	case core.PhaseBlocked, core.PhaseNeedsGrant:
		return false
	}
	return true
}

func PaneSandboxed(pane core.Pane) bool {
	return pane.Sandbox.Type != core.SandboxNone && !pane.Sandbox.Unsandboxed
}
