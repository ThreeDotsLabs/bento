package uiview

import (
	"math"
	"time"
)

const (
	TauQuick    = 30 * time.Millisecond
	TauCalm     = 50 * time.Millisecond
	ArriveScale = 0.94
	FadeReduced = 80 * time.Millisecond
	ArriveHead  = 20 * time.Millisecond
)

func Chase(shown, target float64, dt, tau time.Duration) float64 {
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

var StillFrames bool
