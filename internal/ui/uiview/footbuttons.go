package uiview

import (
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type FootButton struct {
	Name, Label, Tip string
	Why              string
	Primary          bool
	Approves         bool
	Chord            bool
	Click            *widget.Clickable
	Do               func()
}

const (
	HandOpenName  = "open-worktree"
	HandOpenLabel = "Open New Worktree…"
	HandEachWords = "Start each with its Open New Worktree… above."
)

func HandInFoot(card core.ApprovalCard) (core.ApprovalItem, bool) {
	rows, only := card.HandRows()
	if !only || len(rows) != 1 {
		return core.ApprovalItem{}, false
	}
	return rows[0], true
}

const FeedbackSignInName = "feedback-sign-in"

type CardSignIn struct {
	Label, Line string
	Do          func()
	Running     bool
}

const ShipSignInName = "ship-sign-in"
