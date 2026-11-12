package noio

import (
	"fmt"
	"runtime/debug"
	"sync"
	"sync/atomic"
)

var (
	forbidden atomic.Bool
	mu        sync.Mutex
	used      []string
)

func Forbid() (allow func()) {
	mu.Lock()
	used = nil
	mu.Unlock()
	forbidden.Store(true)
	return func() { forbidden.Store(false) }
}

func Check(port string) {
	if !forbidden.Load() {
		return
	}
	mu.Lock()
	used = append(used, port+"\n"+string(debug.Stack()))
	mu.Unlock()
	panic(fmt.Sprintf("noio: %s used while real ports are forbidden", port))
}

func Used() []string {
	mu.Lock()
	defer mu.Unlock()
	return append([]string(nil), used...)
}
