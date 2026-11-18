package windowview

import (
	"image"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type LateKey struct {
	Kind lateKind
	Id   core.ID
}

type lateKind uint8

const (
	LateDirty lateKind = iota
	lateDirtyRollup
	latePR
	lateFresh
	lateWrote
)

const arriveFade = 100 * time.Millisecond

type lateValues struct {
	frame uint64
	last  map[LateKey]lateValue
}

type lateValue struct {
	frame   uint64
	present bool
	at      time.Time
}

func (a *lateValues) NextFrame() {
	a.frame++
	for k, v := range a.last {
		if v.frame+1 < a.frame {
			delete(a.last, k)
		}
	}
}

func (a *lateValues) alpha(now time.Time, key LateKey, present, reduceMotion bool) (float32, bool) {
	if a.last == nil {
		a.last = map[LateKey]lateValue{}
	}
	prev, seen := a.last[key]
	cur := lateValue{frame: a.frame, present: present, at: prev.at}
	switch {
	case !present:
		cur.at = time.Time{}
	case seen && !prev.present && prev.frame+1 == a.frame && !reduceMotion:
		cur.at = now.Add(-uiview.ArriveHead)
	}
	a.last[key] = cur
	if cur.at.IsZero() {
		return 1, false
	}
	t := now.Sub(cur.at)
	if t >= arriveFade {
		return 1, false
	}
	p := 1 - float32(t)/float32(arriveFade)
	return 1 - p*p*p, true
}

func (u *WindowView) Arriving(gtx layout.Context, key LateKey, w layout.Widget) layout.Dimensions {
	m := op.Record(gtx.Ops)
	dims := w(gtx)
	call := m.Stop()
	alpha, fading := u.Late.alpha(gtx.Now, key, dims.Size != (image.Point{}), u.ReduceMotion() || uiview.StillFrames)
	if fading {
		u.WakeAt(gtx.Now)
		defer paint.PushOpacity(gtx.Ops, alpha).Pop()
	}
	call.Add(gtx.Ops)
	return dims
}
