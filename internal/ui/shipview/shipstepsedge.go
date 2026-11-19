package shipview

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
)

const shipStepsEdgeLabel = "ship:steps-edge"

const shipStepsDoubleClick = 400 * time.Millisecond

type shipStepsEdge struct {
	tag       struct{}
	dragging  bool
	moved     bool
	startX    float32
	startW    int
	at        int
	lastPress time.Duration
}

func (u *ShipView) shipStepsWidth(gtx layout.Context, room int) int {
	w := u.State().ShipStepsWidth
	if w == 0 {
		w = core.DefaultShipStepsWidth
	}
	return min(gtx.Dp(unit.Dp(w)), room/2)
}

func (e *shipStepsEdge) update(u *ShipView, gtx layout.Context, room int) {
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
			if !e.moved && e.lastPress != 0 && pe.Time-e.lastPress < shipStepsDoubleClick {
				e.lastPress, e.dragging = 0, false
				u.Sink().Push(core.SetShipStepsWidth{})
				continue
			}
			e.dragging, e.moved, e.startX, e.lastPress = true, false, x, pe.Time
			e.startW = int(math.Round(float64(float32(u.shipStepsWidth(gtx, room)) / scale)))
		case pointer.Drag:
			if !e.dragging {
				continue
			}
			delta := int(math.Round(float64((x - e.startX) / scale)))
			if delta == 0 && !e.moved {
				continue
			}
			e.moved = true
			most := int(float32(room/2) / scale)
			w := min(max(e.startW+delta, core.MinShipStepsWidth), max(most, core.MinShipStepsWidth))
			if w != u.State().ShipStepsWidth {
				u.Sink().Push(core.SetShipStepsWidth{Width: w})
			}
		case pointer.Release, pointer.Cancel:
			e.dragging = false
		}
	}
}

func (e *shipStepsEdge) layout(gtx layout.Context, x, height int) {
	hit := gtx.Dp(theme.DragHandleHit)
	defer op.Offset(image.Pt(x-hit/2, 0)).Push(gtx.Ops).Pop()
	size := image.Pt(hit, height)
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &e.tag)
	pointer.CursorColResize.Add(gtx.Ops)
	if e.dragging {
		kit.FillRectAt(gtx, image.Rect(hit/2-gtx.Dp(1), 0, hit/2+gtx.Dp(1), height), theme.Accent)
	}
	kit.Labelled(shipStepsEdgeLabel, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: size} })(gtx)
	e.at = x - hit/2
}
