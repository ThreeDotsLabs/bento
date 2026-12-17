// SPDX-License-Identifier: Unlicense OR MIT

package app

// shadowReach is how far past its frame a window's shadow falls, in
// points: a window 29 points from a display's edge put its shadow over
// it, one 60 points away did not (macOS 26, an active window).
const shadowReach = 64

// screenRect is a rectangle in the screen's points.
type screenRect struct {
	X0, Y0, X1, Y1 float64
}

func (r screenRect) overlaps(s screenRect) bool {
	return r.X0 < s.X1 && s.X0 < r.X1 && r.Y0 < s.Y1 && s.Y0 < r.Y1
}

// shared is the area r and s share.
func (r screenRect) shared(s screenRect) float64 {
	w, h := min(r.X1, s.X1)-max(r.X0, s.X0), min(r.Y1, s.Y1)-max(r.Y0, s.Y0)
	if w <= 0 || h <= 0 {
		return 0
	}
	return w * h
}

// shadowFallsElsewhere reports whether a window's frame or its shadow
// reaches a display other than its own, the one with most of it
// (bento). macOS then composes the window on both displays, and on the
// faster one (a 144 Hz monitor beside the 120 Hz built-in display) it
// dropped 62-64 % of the window's frames: a maximized window, its edge
// on the display's, scrolled and animated at a third of the rate.
// Without its shadow the window keeps to its display.
func shadowFallsElsewhere(win screenRect, screens []screenRect) bool {
	own, most := -1, 0.0
	for i, s := range screens {
		if a := win.shared(s); a > most {
			own, most = i, a
		}
	}
	reach := screenRect{win.X0 - shadowReach, win.Y0 - shadowReach, win.X1 + shadowReach, win.Y1 + shadowReach}
	for i, s := range screens {
		if i != own && reach.overlaps(s) {
			return true
		}
	}
	return false
}
