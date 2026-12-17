// SPDX-License-Identifier: Unlicense OR MIT

//go:build darwin && !ios && !nometal

package app

/*
#include <QuartzCore/QuartzCore.h>

double gio_linkOutputTime(void);
double gio_linkRefresh(void);
*/
import "C"

import (
	"sync/atomic"
	"time"
)

// paced is SetPaced's switch.
var paced atomic.Bool

// SetPaced has the window show each frame a set time after the display
// refresh that started it, and say that time as its FrameEvent's Now
// (bento). Shown as soon as it is drawn, a frame whose CPU and GPU work
// came near a refresh was shown on the next refresh or the one after,
// by a few hundred microseconds either way: frames started on every
// refresh came to the screen 8, 17, 25 ms apart, or two on one refresh,
// and a moving picture jerked. Paced, motion is placed at the time it
// is shown, one refresh later than unpaced: for an animation that has
// to be smooth (the demo's camera and hand), not for typing.
func SetPaced(on bool) { paced.Store(on) }

// pacedNow is the time the frame drawn now is to be shown, as a
// time.Time, and sets presentAt to it; now when unpaced or the display
// link hasn't said its times yet.
func pacedNow(now time.Time) time.Time {
	presentAt = 0
	if !paced.Load() {
		return now
	}
	out, period := float64(C.gio_linkOutputTime()), float64(C.gio_linkRefresh())
	if out == 0 || period == 0 {
		return now
	}
	host := float64(C.CACurrentMediaTime())
	at := pacedAt(out, period, host)
	presentAt = at
	return now.Add(time.Duration((at - host) * float64(time.Second)))
}
