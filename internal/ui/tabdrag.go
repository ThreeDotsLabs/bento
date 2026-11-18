package ui

import (
	"math"
	"time"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const tabDragSlop = 5

const (
	tabDragEdge = 24
	tabDragStep = 6
)

type tabDrag struct {
	tag         int
	id          core.ID
	moving      bool
	landing     bool
	pressX      float32
	pressScroll int
	x           float32
}

func (d *tabDrag) update(u *UI, gtx layout.Context, scrollX int, at func(x int) (core.Tab, bool), drop func() (from, target int)) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &d.tag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Press:
			d.reset()
			if e.Buttons != pointer.ButtonPrimary {
				continue
			}
			tab, ok := at(int(e.Position.X) + scrollX)
			if !ok || u.Row(tab.ID).Extra.Hovered() || u.rename.active(uiview.RenameTab, tab.ID) {
				continue
			}
			d.id, d.pressX, d.pressScroll, d.x = tab.ID, e.Position.X, scrollX, e.Position.X
		case pointer.Drag:
			if d.id == "" {
				continue
			}
			d.x = e.Position.X
			if !d.moving && abs32(d.x-d.pressX) >= float32(gtx.Dp(tabDragSlop)) {
				d.moving = true
			}
		case pointer.Release:
			if !d.moving {
				d.reset()
				continue
			}
			if from, target := drop(); from >= 0 && target != from {
				u.sink.Push(core.MoveTab{ID: d.id, Delta: target - from})
			}
			d.moving, d.landing = false, true
		case pointer.Cancel:
			d.reset()
		}
	}
}

func (d *tabDrag) reset() { *d = tabDrag{tag: d.tag} }

func (d *tabDrag) cancel() bool {
	if !d.moving {
		return false
	}
	d.reset()
	return true
}

func (d *tabDrag) autoScroll(gtx layout.Context, scrollX, limit, avail int) int {
	if !d.moving || limit == 0 {
		return scrollX
	}
	edge, step := float32(gtx.Dp(tabDragEdge)), gtx.Dp(tabDragStep)
	switch {
	case d.x < edge && scrollX > 0:
		scrollX -= step
	case d.x > float32(avail)-edge && scrollX < limit:
		scrollX += step
	default:
		return scrollX
	}
	gtx.Execute(op.InvalidateCmd{})
	return scrollX
}

func tabSlots(xs, ws []int, from, dx int) (dragX, target, gapX int, placed []int) {
	total := 0
	for _, w := range ws {
		total += w
	}
	w := ws[from]
	dragX = min(max(xs[from]+dx, 0), total-w)
	for i := range xs {
		mid := xs[i] + ws[i]/2
		switch {
		case i < from && mid <= dragX, i > from && mid < dragX+w:
			target++
		}
	}
	placed = make([]int, len(xs))
	placed[from] = dragX
	x, slot := 0, 0
	for i := range xs {
		if i == from {
			continue
		}
		if slot == target {
			gapX = x
			x += w
		}
		placed[i] = x
		x += ws[i]
		slot++
	}
	if slot == target {
		gapX = x
	}
	return dragX, target, gapX, placed
}

const tabSlideTau = uiview.TauQuick

type tabSlide struct {
	shown map[core.ID]float64
	at    time.Time
}

func (s *tabSlide) step(gtx layout.Context, ids []core.ID, rest, xs []int, held int, active bool) {
	if s.shown == nil {
		if !active {
			return
		}
		s.shown = make(map[core.ID]float64, len(ids))
		for i, id := range ids {
			s.shown[id] = float64(rest[i])
		}
	}
	dt := 0.0
	if !s.at.IsZero() {
		dt = min(max(gtx.Now.Sub(s.at).Seconds(), 0), 0.1)
	}
	s.at = gtx.Now
	k := 1 - math.Exp(-dt/tabSlideTau.Seconds())
	shown := make(map[core.ID]float64, len(ids))
	settled := true
	for i, id := range ids {
		target := float64(xs[i])
		x, ok := s.shown[id]
		switch {
		case i == held || !ok:
			x = target
		default:
			x += (target - x) * k
		}
		if math.Abs(target-x) < 0.5 {
			x = target
		} else {
			settled = false
		}
		shown[id] = x
		xs[i] = int(math.Round(x))
	}
	if settled && !active {
		*s = tabSlide{}
		return
	}
	s.shown = shown
	if !settled {
		gtx.Execute(op.InvalidateCmd{})
	}
}

func abs32(f float32) float32 {
	if f < 0 {
		return -f
	}
	return f
}
