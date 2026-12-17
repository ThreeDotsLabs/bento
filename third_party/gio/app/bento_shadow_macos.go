// SPDX-License-Identifier: Unlicense OR MIT

//go:build darwin && !ios

package app

/*
#include <CoreGraphics/CoreGraphics.h>
*/
import "C"

import "unsafe"

// gio_shadowFallsElsewhere is shadowFallsElsewhere for gio_fitShadow:
// the window's frame, and n screens' frames as x0, y0, x1, y1 each.
//
//export gio_shadowFallsElsewhere
func gio_shadowFallsElsewhere(x0, y0, x1, y1 C.CGFloat, frames *C.CGFloat, n C.int) C.int {
	fs := unsafe.Slice((*C.CGFloat)(frames), int(n)*4)
	screens := make([]screenRect, n)
	for i := range screens {
		screens[i] = screenRect{float64(fs[4*i]), float64(fs[4*i+1]), float64(fs[4*i+2]), float64(fs[4*i+3])}
	}
	if shadowFallsElsewhere(screenRect{float64(x0), float64(y0), float64(x1), float64(y1)}, screens) {
		return 1
	}
	return 0
}
