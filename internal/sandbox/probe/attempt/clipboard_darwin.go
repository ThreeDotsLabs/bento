//go:build darwin && cgo

package attempt

//#include <stdlib.h>
//#include <mach/mach.h>
//#include <servers/bootstrap.h>
//static kern_return_t lookUp(const char *name) {
//	mach_port_t port = MACH_PORT_NULL;
//	kern_return_t kr = bootstrap_look_up(bootstrap_port, name, &port);
//	if (kr == KERN_SUCCESS) {
//		mach_port_deallocate(mach_task_self(), port);
//	}
//	return kr;
//}
import "C"

import (
	"syscall"
	"unsafe"
)

const pasteboardService = "com.apple.pasteboard.1"

func readClipboard() error {
	name := C.CString(pasteboardService)
	defer C.free(unsafe.Pointer(name))
	if C.lookUp(name) != C.KERN_SUCCESS {
		return syscall.EPERM
	}
	return nil
}
