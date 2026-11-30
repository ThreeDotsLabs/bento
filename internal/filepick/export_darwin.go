//go:build darwin

package filepick

import "C"

import "github.com/ThreeDotsLabs/bento/internal/crash"

//export bentoPicked
func bentoPicked(id C.long, path *C.char, cancelled C.int) {
	defer crash.Recover("taking the Open panel's answer")
	p := ""
	if path != nil {
		p = C.GoString(path)
	}
	n, gone := int64(id), cancelled != 0
	crash.Go("taking the Open panel's answer", func() { picked(n, p, gone) })
}
