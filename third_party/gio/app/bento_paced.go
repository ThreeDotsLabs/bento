// SPDX-License-Identifier: Unlicense OR MIT

package app

import "math"

// pacedAt is when a paced frame is shown (SetPaced), in host seconds:
// half a refresh after out, the refresh the display link's callback is
// for, so the refresh picked doesn't hang on a few microseconds, the
// one after that leaving the frame its CPU and GPU work. A frame started
// late, out a refresh or more behind host, goes to the first refresh
// at least half one ahead.
func pacedAt(out, period, host float64) float64 {
	at := out + period/2
	if short := host + period/2 - at; short > 0 {
		at += math.Ceil(short/period) * period
	}
	return at
}
