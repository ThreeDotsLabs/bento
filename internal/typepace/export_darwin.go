//go:build darwin

package typepace

import "C"

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/crash"
)

//export bentoTypeSaw
func bentoTypeSaw(age C.double, fps C.int) {
	defer crash.Recover("measuring a key")
	recorder.SetRefresh(int(fps))
	recorder.Key(time.Now(), time.Duration(float64(age)*float64(time.Second)))
}
