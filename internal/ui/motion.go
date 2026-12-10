package ui

import (
	"image"
	"math"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func SetStillFrames(on bool) { uiview.StillFrames, kit.StillFrames = on, on }

func (u *UI) Progress(gtx layout.Context, a *menus.Arrival) (p float32, scale float32) {
	return u.progressWith(gtx, a, uiview.TauCalm)
}

func (u *UI) progressWith(gtx layout.Context, a *menus.Arrival, tau time.Duration) (p float32, scale float32) {
	if uiview.StillFrames {
		return 1, 1
	}
	if a.At.IsZero() {
		a.At = gtx.Now.Add(-uiview.ArriveHead)
	}
	t := gtx.Now.Sub(a.At)
	if u.reduceMotion {
		if t >= uiview.FadeReduced {
			return 1, 1
		}
		u.WakeAt(gtx.Now)
		return float32(t) / float32(uiview.FadeReduced), 1
	}
	p = float32(1 - math.Exp(-t.Seconds()/tau.Seconds()))
	if p > 0.995 {
		return 1, 1
	}
	u.WakeAt(gtx.Now)
	return p, uiview.ArriveScale + (1-uiview.ArriveScale)*p
}

const levelShift = 24

type levelPush struct {
	arr menus.Arrival
	on  bool
	dir int
}

func (l *levelPush) start(dir int) {
	l.arr.Reset()
	l.on, l.dir = true, dir
}

func (u *UI) pushed(gtx layout.Context, l *levelPush) func() {
	if !l.on {
		return func() {}
	}
	p, _ := u.progressWith(gtx, &l.arr, uiview.TauQuick)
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
