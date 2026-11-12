//go:build darwin

package scrollpace

import "C"

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/crash"
)

//export bentoScrollSaw
func bentoScrollSaw(age C.double) {
	defer crash.Recover("measuring a scroll")
	recorder.Event(time.Now(), time.Duration(float64(age)*float64(time.Second)))
}
