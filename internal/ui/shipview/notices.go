package shipview

import (
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type NoticeButtons struct {
	Open                   widget.Clickable
	Close, Retry, Settings widget.Clickable
	Output, Cancel         widget.Clickable
	actions                map[int]*widget.Clickable
	OutputOpen             *bool
	Out                    uiview.OutputState
	ShowAll, CopyWords     widget.Clickable
	WordsOpen              bool
	WordsSel               widget.Selectable
	WordsList              widget.List
	CopiedAt               time.Time
	WordsBoxH              int
	Quiet                  widget.Clickable
	Total                  kit.Tooltip
	Over                   widget.Clickable
	Hovered                bool
	Cornered               bool
	forUntil               time.Time
	forTime                time.Duration
	held                   bool
	Arr                    menus.Arrival
	shape                  string
	shapeAt                time.Time
	Dropped                bool
	AboutSettings          bool
	AnswersCard            bool
	RunH, RunCloseY        int
	Line                   asksheet.ResultLine
	Sheet                  asksheet.Sheet
}

func (b *NoticeButtons) TimeFor(n core.Notice, now time.Time) time.Duration {
	if n.Held {
		b.held = true
	}
	if b.forUntil.IsZero() || n.Until != b.forUntil && !b.held {
		b.forUntil = n.Until
		b.forTime = max(n.Until.Sub(now), 0)
	}
	return b.forTime
}

func noticeShape(n core.Notice) string {
	var b strings.Builder
	if n.Progress != nil && n.Progress.Running && n.Progress.Cancel != nil {
		b.WriteString("cancel|")
	}
	for _, a := range n.Actions {
		b.WriteString(a.Label)
		b.WriteByte('|')
	}
	return b.String()
}

func (b *NoticeButtons) Guarded(u *ShipView, gtx layout.Context, n core.Notice) bool {
	if s := noticeShape(n); s != b.shape {
		if b.shape != "" {
			b.shapeAt = gtx.Now
		}
		b.shape = s
	}
	left := uiview.NoticeSwapGuard - gtx.Now.Sub(b.shapeAt)
	if b.shapeAt.IsZero() || left <= 0 {
		return false
	}
	u.WakeAt(gtx.Now.Add(left))
	return true
}

func (b *NoticeButtons) Action(i int) *widget.Clickable {
	if b.actions == nil {
		b.actions = map[int]*widget.Clickable{}
	}
	c, ok := b.actions[i]
	if !ok {
		c = &widget.Clickable{}
		b.actions[i] = c
	}
	return c
}

func (b *NoticeButtons) OutputShown(n core.Notice) bool {
	if b.OutputOpen != nil {
		return *b.OutputOpen
	}
	return n.Progress != nil && n.Progress.Opened
}
