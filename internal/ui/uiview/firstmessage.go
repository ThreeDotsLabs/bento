package uiview

import (
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

type FirstMessageState struct {
	Fold, ShowAll     widget.Clickable
	Folded, IssueOpen bool
	Added             widget.Clickable
	AddedOpen         bool
}

func FirstMessageAgent(card core.ApprovalCard, it core.ApprovalItem) string {
	return StartAgentName(card, it)
}
