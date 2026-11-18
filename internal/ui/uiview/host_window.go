package uiview

import (
	"time"

	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

type CardHome struct {
	Shown  int
	Held   core.ApprovalCard
	Last   core.ApprovalCard
	Frame  uint64
	Landed time.Time
	Show   widget.Clickable
	List   widget.List
	Morph  RowMorph
}
