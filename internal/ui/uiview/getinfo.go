package uiview

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

func InfoStartedIn(pane core.Pane, r PaneRun) core.Sandbox {
	if sb, ok := sandbox.FromKey(pane.Sandbox.Key); ok {
		return sb
	}
	return r.Sb
}
