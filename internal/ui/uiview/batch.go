package uiview

import (
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

type HereWidgets struct {
	Dismiss widget.Clickable
}

type BatchWidgets struct {
	Send, Discard, Prev, Next, BalloonOK widget.Clickable
	Button                               widget.Clickable
	Cursor                               core.ID
	Here                                 map[core.ID]*HereWidgets
	Dismissed                            map[core.ID]string
	CommitRow, PullsRow, BranchRow       widget.Clickable
	CommitTabRow                         widget.Clickable
}
