package appearance

import (
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/crash"
)

type System struct {
	ReduceMotion     bool
	IncreaseContrast bool
	DoubleClick      time.Duration
}

var access struct {
	sync.Mutex
	fn func()
}

func WatchAccessibility(fn func()) {
	access.Lock()
	access.fn = fn
	access.Unlock()
	startWatchingAccess()
}

func accessChanged() {
	access.Lock()
	fn := access.fn
	access.Unlock()
	if fn != nil {
		crash.Go("following the system's accessibility settings", fn)
	}
}
