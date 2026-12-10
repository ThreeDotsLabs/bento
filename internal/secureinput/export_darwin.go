//go:build darwin && cgo

package secureinput

import "C"

import "github.com/ThreeDotsLabs/bento/internal/crash"

//export bentoSecureChanged
func bentoSecureChanged() {
	defer crash.Recover("hearing the screen lock or wake")
	notify()
}
