package closeguard

import "sync"

var ask struct {
	sync.Mutex
	fn func() bool
}

func Guard(view uintptr, fn func() bool) {
	ask.Lock()
	ask.fn = fn
	ask.Unlock()
	if view != 0 {
		guard(view)
	}
}

func mayClose() bool {
	ask.Lock()
	fn := ask.fn
	ask.Unlock()
	return fn == nil || fn()
}

func HideApp() { hideApp() }

func WakeApp() { wakeApp() }
