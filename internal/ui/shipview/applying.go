package shipview

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func LiveWords(p core.RowProgress) string {
	w := p.Words()
	if p.Step != "" && p.Line != "" {
		w += " · " + p.Line
	}
	return w
}

func cancelWords(it core.ApprovalItem, p core.RowProgress, single bool) string {
	after := "; the rows after it don't run."
	if single {
		after = "."
	}
	switch {
	case p.NoCancel != "":
		return uiview.Sentence(p.NoCancel)
	case p.Cancelling && p.EndsFirst:
		if single {
			return "Cancelled: " + core.RowNoun(it) + " ends."
		}
		return "Cancelled: " + core.RowNoun(it) + " ends, and the rows after it don't run."
	case p.EndsFirst:
		return "Cancel lets " + core.RowNoun(it) + " end" + after
	case it.Kind == core.KindUseSpace:
		return "Cancel stops the clone and removes its half-made folder" + after
	case it.Kind == core.KindCreateWorktree && core.InWorktree(it):
		return "Cancel stops " + core.RowNoun(it) + "; the worktree and its files stay" + after
	case it.Kind == core.KindCreateWorktree:
		return "Cancel stops the worktree's creation; what it made stays" + after
	case it.Kind == core.KindMoveChanges:
		return "Cancel stops the move before anything is taken out: nothing moves, and a worktree it made is removed again" + after
	}
	return "Cancel stops " + core.RowNoun(it) + after
}
