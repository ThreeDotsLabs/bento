//go:build darwin

package closeguard

import "C"

import "github.com/ThreeDotsLabs/bento/internal/crash"

//export bentoWindowMayClose
func bentoWindowMayClose() C.int {
	defer crash.Recover("asking whether the window may close")
	if mayClose() {
		return 1
	}
	return 0
}
