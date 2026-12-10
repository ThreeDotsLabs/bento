package display

import (
	"fmt"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/crash"
)

type Info struct {
	WidthMM, WidthPt float64
	BuiltIn          bool
	Hz               int
}

func (i Info) String() string {
	if !i.Known() {
		if i.Hz == 0 {
			return "unknown"
		}
		return fmt.Sprintf("%d Hz", i.Hz)
	}
	where := "external"
	if i.BuiltIn {
		where = "built-in"
	}
	if i.Hz == 0 {
		return where
	}
	return fmt.Sprintf("%s %d Hz", where, i.Hz)
}

func (i Info) Known() bool { return i.WidthMM > 0 && i.WidthPt > 0 }

func (i Info) PointsPerInch() float64 {
	if !i.Known() {
		return 0
	}
	return i.WidthPt / (i.WidthMM / 25.4)
}

var state struct {
	sync.Mutex
	info Info
	fn   func()
}

func Current() Info {
	state.Lock()
	defer state.Unlock()
	return state.info
}

func Watch(view uintptr, fn func()) {
	state.Lock()
	state.fn = fn
	state.Unlock()
	watch(view)
}

func set(info Info) {
	state.Lock()
	same := state.info == info
	state.info = info
	fn := state.fn
	state.Unlock()
	if !same && fn != nil {
		crash.Go("following the window's display", fn)
	}
}
