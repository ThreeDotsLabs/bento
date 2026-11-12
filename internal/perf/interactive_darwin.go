//go:build darwin && cgo

package perf

//#include <pthread.h>
//#include <pthread/qos.h>
//static int bento_interactive(void) {
//	return pthread_set_qos_class_self_np(QOS_CLASS_USER_INTERACTIVE, 0);
//}
//static int bento_qos_self(void) {
//	return (int)qos_class_self();
//}
import "C"

import (
	"fmt"
	"runtime"
	"syscall"
)

func Interactive() error {
	runtime.LockOSThread()
	if rc := C.bento_interactive(); rc != 0 {
		return fmt.Errorf("asking macOS to run the window's thread first: %w", syscall.Errno(rc))
	}
	return nil
}

func threadQoS() string {
	switch C.bento_qos_self() {
	case C.QOS_CLASS_USER_INTERACTIVE:
		return "user-interactive"
	case C.QOS_CLASS_USER_INITIATED:
		return "user-initiated"
	case C.QOS_CLASS_DEFAULT:
		return "default"
	case C.QOS_CLASS_UTILITY:
		return "utility"
	case C.QOS_CLASS_BACKGROUND:
		return "background"
	}
	return "unspecified"
}
