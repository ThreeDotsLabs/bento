package app

import "sync/atomic"

// bento: on Linux a close the window manager asks for (X11's
// WM_DELETE_WINDOW, Wayland's xdg_toplevel close) went straight to
// DestroyEvent, so bento couldn't ask first about what holds its quit
// (failed-move 15.9 point 2). macOS asks the window itself
// (windowShouldClose:, bento's closeguard); here the event loop asks
// the function set with SetCloseAsk.

var closeAsk atomic.Pointer[func() bool]

// SetCloseAsk sets what a close the window manager asks for asks first:
// false keeps the window. It runs on the window's event goroutine and
// must not wait for it (Perform, Option and Invalidate from there do).
// nil: every close goes, as upstream.
func SetCloseAsk(fn func() bool) {
	if fn == nil {
		closeAsk.Store(nil)
		return
	}
	closeAsk.Store(&fn)
}

// closeAsked reports whether the asked-for close goes.
func closeAsked() bool {
	fn := closeAsk.Load()
	return fn == nil || (*fn)()
}
