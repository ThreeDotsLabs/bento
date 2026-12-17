//go:build darwin

package notify

//#cgo LDFLAGS: -framework AudioToolbox -framework CoreFoundation
//#include <stdlib.h>
//#include <dispatch/dispatch.h>
//#include <AudioToolbox/AudioToolbox.h>
//static OSStatus bentoPlaySound(const char *path) {
//	CFURLRef url = CFURLCreateFromFileSystemRepresentation(NULL, (const UInt8 *)path, strlen(path), false);
//	if (url == NULL) {
//		return -1;
//	}
//	SystemSoundID sound = 0;
//	OSStatus st = AudioServicesCreateSystemSoundID(url, &sound);
//	CFRelease(url);
//	if (st != noErr) {
//		return st;
//	}
//	dispatch_semaphore_t done = dispatch_semaphore_create(0);
//	AudioServicesPlaySystemSoundWithCompletion(sound, ^{
//		dispatch_semaphore_signal(done);
//	});
//	dispatch_semaphore_wait(done, dispatch_time(DISPATCH_TIME_NOW, 35LL * NSEC_PER_SEC));
//	AudioServicesDisposeSystemSoundID(sound);
//	return noErr;
//}
import "C"

import (
	"fmt"
	"unsafe"
)

func init() { nativePlay = playSystemSound }

func playSystemSound(path string) error {
	cpath := C.CString(path)
	defer C.free(unsafe.Pointer(cpath))
	if st := C.bentoPlaySound(cpath); st != 0 {
		return fmt.Errorf("macOS can't play it as a sound (OSStatus %d)", int32(st))
	}
	return nil
}
