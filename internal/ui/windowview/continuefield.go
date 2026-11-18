package windowview

import "github.com/ThreeDotsLabs/bento/internal/core"

func continueBarShown(pane core.Pane) bool {
	return pane.ContinueNext != nil && (pane.ContinueNext.ByHand() || pane.ContinueNext.Starting)
}
