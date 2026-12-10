package uiview

import "github.com/ThreeDotsLabs/bento/internal/core"

func StartStopped(pane core.Pane) bool {
	return pane.Sandbox.Phase == core.PhaseBlocked || pane.DidntStart()
}

func NotAttached(pane core.Pane) bool {
	return pane.StartErrorAttach || (StartStopped(pane) && pane.Sandbox.Unattached)
}

func JoinEnded(pane core.Pane) bool {
	return pane.JoinedFrom != "" && pane.StartErrorAttach
}

func NotTyped(pane core.Pane) bool {
	return StartStopped(pane) || JoinEnded(pane)
}
