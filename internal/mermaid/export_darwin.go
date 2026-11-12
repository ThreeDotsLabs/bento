//go:build darwin

package mermaid

// #include <stdint.h>
import "C"

import "github.com/ThreeDotsLabs/bento/internal/crash"

import "errors"

//export bentoMermaidDone
func bentoMermaidDone(id C.uintptr_t, png *C.char, msg *C.char) {
	defer crash.Recover("taking a drawn Mermaid diagram")
	mu.Lock()
	ch, ok := pending[uintptr(id)]
	delete(pending, uintptr(id))
	mu.Unlock()
	if !ok {
		return
	}
	if msg != nil {
		ch <- result{err: errors.New(C.GoString(msg))}
		return
	}
	ch <- result{png: C.GoString(png)}
}
