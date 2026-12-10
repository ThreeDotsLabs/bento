package windowview

import (
	"image"
	"math"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const askEdgeDoubleClick = 400 * time.Millisecond

type askEdge struct {
	tag       struct{}
	dragging  bool
	moved     bool
	diff      bool
	startX    float32
	startW    int
	at        int
	lastPress time.Duration
}

func AskEdgeLabel(pane core.ID) string { return "ask:" + string(pane) + ":edge" }

func (u *WindowView) askWidthDp(diff bool) int {
	s := u.State()
	if diff {
		if s.AskDiffWidth != 0 {
			return s.AskDiffWidth
		}
		return core.DefaultAskDiffWidth
	}
	if s.AskWidth != 0 {
		return s.AskWidth
	}
	return core.DefaultAskWidth
}

func (u *WindowView) askWidth(gtx layout.Context, diff bool, room int) int {
	return min(gtx.Dp(unit.Dp(u.askWidthDp(diff))), room-2*gtx.Dp(uiview.AskSide))
}

func (e *askEdge) update(u *WindowView, gtx layout.Context, diff bool, room int) {
	scale := gtx.Metric.PxPerDp
	if scale == 0 {
		scale = 1
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &e.tag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		x := pe.Position.X + float32(e.at)
		switch pe.Kind {
		case pointer.Press:
			if !e.moved && e.lastPress != 0 && pe.Time-e.lastPress < askEdgeDoubleClick {
				e.lastPress, e.dragging = 0, false
				u.Sink().Push(core.SetAskWidth{Diff: diff})
				continue
			}
			e.dragging, e.moved, e.diff, e.startX, e.lastPress = true, false, diff, x, pe.Time
			e.startW = int(math.Round(float64(float32(u.askWidth(gtx, diff, room)) / scale)))
		case pointer.Drag:
			if !e.dragging {
				continue
			}
			delta := int(math.Round(float64((x - e.startX) / scale)))
			if delta == 0 && !e.moved {
				continue
			}
			e.moved = true
			most := int(float32(room-2*gtx.Dp(uiview.AskSide)) / scale)
			w := min(max(e.startW+delta, core.MinAskWidth), max(most, core.MinAskWidth))
			if w != u.askWidthDp(e.diff) {
				u.Sink().Push(core.SetAskWidth{Width: w, Diff: e.diff})
			}
		case pointer.Release, pointer.Cancel:
			e.dragging = false
		}
	}
}

func (e *askEdge) layout(gtx layout.Context, pane core.ID, x, y, height int) {
	hit := gtx.Dp(theme.DragHandleHit)
	defer op.Offset(image.Pt(x-hit/2, y)).Push(gtx.Ops).Pop()
	size := image.Pt(hit, height)
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &e.tag)
	pointer.CursorColResize.Add(gtx.Ops)
	if e.dragging {
		kit.FillRectAt(gtx, image.Rect(hit/2-gtx.Dp(1), 0, hit/2+gtx.Dp(1), height), theme.Accent)
	}
	kit.Labelled(AskEdgeLabel(pane), func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: size} })(gtx)
	e.at = x - hit/2
}
