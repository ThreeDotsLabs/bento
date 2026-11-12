package ui

import (
	"image"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
)

const (
	tauQuick    = 30 * time.Millisecond
	tauCalm     = 50 * time.Millisecond
	arriveScale = 0.94
	fadeReduced = 80 * time.Millisecond
	arriveHead  = 20 * time.Millisecond
)

func chase(shown, target float64, dt, tau time.Duration) float64 {
	if tau <= 0 || dt <= 0 {
		if dt <= 0 {
			return shown
		}
		return target
	}
	shown += (target - shown) * (1 - math.Exp(-dt.Seconds()/tau.Seconds()))
	if math.Abs(target-shown) < 0.5 {
		return target
	}
	return shown
}

type arrival struct {
	at time.Time
}

func (a *arrival) reset() { a.at = time.Time{} }

var stillFrames bool

func SetStillFrames(on bool) { stillFrames = on }

func (u *UI) progress(gtx layout.Context, a *arrival) (p float32, scale float32) {
	return u.progressWith(gtx, a, tauCalm)
}

func (u *UI) progressWith(gtx layout.Context, a *arrival, tau time.Duration) (p float32, scale float32) {
	if stillFrames {
		return 1, 1
	}
	if a.at.IsZero() {
		a.at = gtx.Now.Add(-arriveHead)
	}
	t := gtx.Now.Sub(a.at)
	if u.reduceMotion {
		if t >= fadeReduced {
			return 1, 1
		}
		u.wakeAt(gtx.Now)
		return float32(t) / float32(fadeReduced), 1
	}
	p = float32(1 - math.Exp(-t.Seconds()/tau.Seconds()))
	if p > 0.995 {
		return 1, 1
	}
	u.wakeAt(gtx.Now)
	return p, arriveScale + (1-arriveScale)*p
}

func arrive(gtx layout.Context, origin image.Point, p, scale float32) func() {
	if p >= 1 {
		return func() {}
	}
	fade := paint.PushOpacity(gtx.Ops, p)
	o := f32.Pt(float32(origin.X), float32(origin.Y))
	grow := op.Affine(f32.Affine2D{}.Scale(o, f32.Pt(scale, scale))).Push(gtx.Ops)
	return func() {
		grow.Pop()
		fade.Pop()
	}
}

const levelShift = 24

type levelPush struct {
	arr arrival
	on  bool
	dir int
}

func (l *levelPush) start(dir int) {
	l.arr.reset()
	l.on, l.dir = true, dir
}

func (u *UI) pushed(gtx layout.Context, l *levelPush) func() {
	if !l.on {
		return func() {}
	}
	p, _ := u.progressWith(gtx, &l.arr, tauQuick)
	if p >= 1 {
		l.on = false
		return func() {}
	}
	shift := 0
	if !u.reduceMotion {
		shift = int(float32(gtx.Dp(levelShift))*(1-p)) * l.dir
	}
	off := op.Offset(image.Pt(shift, 0)).Push(gtx.Ops)
	fade := paint.PushOpacity(gtx.Ops, p)
	return func() {
		fade.Pop()
		off.Pop()
	}
}
