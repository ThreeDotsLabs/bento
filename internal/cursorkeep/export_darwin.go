//go:build darwin

package cursorkeep

import "C"

import (
	"sync/atomic"
	"time"

	"gioui.org/io/pointer"

	"github.com/ThreeDotsLabs/bento/internal/crash"
)

var shape atomic.Pointer[pointer.Cursor]

var lines = make(chan string, 64)

//export bentoCursorWanted
func bentoCursorWanted() C.int {
	defer crash.Recover("asking whether the pointer is wanted")
	p := shape.Load()
	if p == nil {
		return 0
	}
	return C.int(number(*p))
}

//export bentoCursorPutBack
func bentoCursorPutBack(onScreen, after, ms C.int) {
	defer crash.Recover("putting the pointer back")
	p := shape.Load()
	if p == nil {
		return
	}
	select {
	case lines <- line(time.Now(), *p, onScreen != 0, int(after), int(ms)):
	default:
	}
}
