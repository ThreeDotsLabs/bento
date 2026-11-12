package appearance

import (
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/crash"
)

var watch struct {
	sync.Mutex
	fn func()
}

func Watch(fn func()) {
	watch.Lock()
	watch.fn = fn
	watch.Unlock()
	startWatching()
}

func changed() {
	watch.Lock()
	fn := watch.fn
	watch.Unlock()
	if fn != nil {
		crash.Go("following the system appearance", fn)
	}
}
