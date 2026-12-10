package secureinput

import (
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/crash"
)

type System interface {
	Enable()
	Disable()
	Away() bool
	Holder() string
}

const Why = "Linux has no secure input. Wayland already keeps other apps from your keys; X11 doesn't."

var watch struct {
	sync.Mutex
	changed func()
}

func notify() {
	watch.Lock()
	f := watch.changed
	watch.Unlock()
	if f != nil {
		crash.Go("following the screen lock or wake", f)
	}
}
