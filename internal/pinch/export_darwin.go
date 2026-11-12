//go:build darwin

package pinch

import "C"

import "github.com/ThreeDotsLabs/bento/internal/crash"

//export bentoPinched
func bentoPinched(magnification C.double) {
	defer crash.Recover("zooming with a pinch")
	pinched(float64(magnification))
}
