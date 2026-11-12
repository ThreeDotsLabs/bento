//go:build darwin

package browser

//#cgo CFLAGS: -x objective-c -fobjc-arc
//#cgo LDFLAGS: -framework AppKit
//#import <AppKit/AppKit.h>
//#include <stdlib.h>
//#include <string.h>
//static char *bentoBrowser(void) {
//	@autoreleasepool {
//		NSURL *page = [NSURL URLWithString:@"https://example.com"];
//		NSURL *app = [[NSWorkspace sharedWorkspace] URLForApplicationToOpenURL:page];
//		if (app == nil) {
//			return NULL;
//		}
//		NSString *name = [[NSFileManager defaultManager] displayNameAtPath:app.path];
//		if ([name hasSuffix:@".app"]) {
//			name = [name stringByDeletingPathExtension];
//		}
//		return name.length > 0 ? strdup(name.UTF8String) : NULL;
//	}
//}
import "C"

import "unsafe"

func Default() string {
	name := C.bentoBrowser()
	if name == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(name))
	return C.GoString(name)
}
