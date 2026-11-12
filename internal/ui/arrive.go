package ui

import (
	"image"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const arriveFade = 100 * time.Millisecond

type lateValues struct {
	frame uint64
	last  map[lateKey]lateValue
}

type lateKey struct {
	kind lateKind
	id   core.ID
}

type lateKind uint8

const (
	lateDirty lateKind = iota
	lateDirtyRollup
	latePR
	lateFresh
	lateWrote
)

type lateValue struct {
	frame   uint64
	present bool
	at      time.Time
}

func (a *lateValues) nextFrame() {
	a.frame++
	for k, v := range a.last {
		if v.frame+1 < a.frame {
			delete(a.last, k)
		}
	}
}

func (a *lateValues) alpha(now time.Time, key lateKey, present, reduceMotion bool) (float32, bool) {
	if a.last == nil {
		a.last = map[lateKey]lateValue{}
	}
	prev, seen := a.last[key]
	cur := lateValue{frame: a.frame, present: present, at: prev.at}
	switch {
	case !present:
		cur.at = time.Time{}
	case seen && !prev.present && prev.frame+1 == a.frame && !reduceMotion:
		cur.at = now.Add(-arriveHead)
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

func (u *UI) arriving(gtx layout.Context, key lateKey, w layout.Widget) layout.Dimensions {
	m := op.Record(gtx.Ops)
	dims := w(gtx)
	call := m.Stop()
	alpha, fading := u.late.alpha(gtx.Now, key, dims.Size != (image.Point{}), u.reduceMotion || stillFrames)
	if fading {
		u.wakeAt(gtx.Now)
		defer paint.PushOpacity(gtx.Ops, alpha).Pop()
	}
	call.Add(gtx.Ops)
	return dims
}
