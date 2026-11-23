//go:build darwin

package trash

//#cgo CFLAGS: -x objective-c -fobjc-arc
//#cgo LDFLAGS: -framework Foundation
//#import <Foundation/Foundation.h>
//#include <stdlib.h>
//#include <string.h>
//static char *bentoTrash(const char *path, char **errOut) {
//	@autoreleasepool {
//		NSURL *url = [NSURL fileURLWithPath:[NSString stringWithUTF8String:path]];
//		NSURL *out = nil;
//		NSError *err = nil;
//		if (![[NSFileManager defaultManager] trashItemAtURL:url resultingItemURL:&out error:&err] || out == nil) {
//			NSString *msg = err != nil ? err.localizedDescription : @"the Trash took nothing";
//			*errOut = strdup(msg.UTF8String);
//			return NULL;
//		}
//		return strdup(out.path.UTF8String);
//	}
//}
import "C"

import (
	"errors"
	"unsafe"
)

type System = Mac

type Mac struct{}

func (Mac) Trash(path string) (string, error) {
	cs := C.CString(path)
	defer C.free(unsafe.Pointer(cs))
	var cerr *C.char
	out := C.bentoTrash(cs, &cerr)
	if out == nil {
		defer C.free(unsafe.Pointer(cerr))
		return "", errors.New(C.GoString(cerr))
	}
	defer C.free(unsafe.Pointer(out))
	return C.GoString(out), nil
}
