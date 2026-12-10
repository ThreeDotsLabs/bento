package windowview

import "github.com/ThreeDotsLabs/bento/internal/core"

func continueBarShown(s *core.State, pane core.Pane) bool {
	if s.MoveOnToast(pane.ID) {
		return false
	}
	if pane.MoveBegun != nil {
		return true
	}
	if pc := pane.ContinueNext; pc != nil && pc.Fork && pc.Took {
		return false
	}
	return pane.ContinueNext != nil && (pane.ContinueNext.ByHand() || pane.ContinueNext.Starting)
}

func moveToastShown(s *core.State, pane core.Pane) bool {
	return s.MoveOnToast(pane.ID) || pane.ContinueStopped != nil && pane.ContinueNext == nil && pane.MoveBegun == nil
}

func moveLeaves(pane core.Pane) bool {
	return pane.ContinueNext != nil && pane.ContinueNext.Starting && !pane.ContinueNext.Fork && pane.ContinueNext.Goes
}
