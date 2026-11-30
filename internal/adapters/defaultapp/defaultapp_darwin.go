//go:build darwin

package defaultapp

//#cgo CFLAGS: -x objective-c -fobjc-arc
//#cgo LDFLAGS: -framework AppKit
//#import <AppKit/AppKit.h>
//#include <stdlib.h>
//#include <string.h>
//static char *bentoDefaultApp(const char *target, int isURL) {
//	@autoreleasepool {
//		NSString *s = [NSString stringWithUTF8String:target];
//		if (s == nil) {
//			return NULL;
//		}
//		NSURL *u = isURL ? [NSURL URLWithString:s] : [NSURL fileURLWithPath:s];
//		if (u == nil) {
//			return NULL;
//		}
//		NSURL *app = [[NSWorkspace sharedWorkspace] URLForApplicationToOpenURL:u];
//		if (app == nil) {
//			return NULL;
//		}
//		NSString *name = [[NSFileManager defaultManager] displayNameAtPath:app.path];
//		if ([name.pathExtension caseInsensitiveCompare:@"app"] == NSOrderedSame) {
//			name = name.stringByDeletingPathExtension;
//		}
//		if (name.length == 0) {
//			return NULL;
//		}
//		return strdup(name.UTF8String);
//	}
//}
import "C"

import (
	"path/filepath"
	"unsafe"
)

func Name(target string) string {
	cs := C.CString(target)
	defer C.free(unsafe.Pointer(cs))
	isURL := C.int(1)
	if filepath.IsAbs(target) {
		isURL = 0
	}
	out := C.bentoDefaultApp(cs, isURL)
	if out == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(out))
	return C.GoString(out)
}
