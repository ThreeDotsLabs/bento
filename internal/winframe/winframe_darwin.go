//go:build darwin

package winframe

//#cgo CFLAGS: -x objective-c -fobjc-arc
//#cgo LDFLAGS: -framework AppKit
//#import <AppKit/AppKit.h>
//#include <stdlib.h>
//#include <string.h>
//static void bentoRememberFrame(CFTypeRef viewRef) {
//	NSView *view = (__bridge NSView *)viewRef;
//	dispatch_async(dispatch_get_main_queue(), ^{
//		NSWindow *window = view.window;
//		NSString *name = @"bento";
//		if (window == nil || [window.frameAutosaveName isEqualToString:name]) {
//			return;
//		}
//		[window setFrameUsingName:name];
//		[window setFrameAutosaveName:name];
//	});
//}
//static char *bentoSavedFrame(void) {
//	NSString *s = [[NSUserDefaults standardUserDefaults] stringForKey:@"NSWindow Frame bento"];
//	if (s == nil) {
//		return NULL;
//	}
//	const char *utf8 = [s UTF8String];
//	if (utf8 == NULL) {
//		return NULL;
//	}
//	return strdup(utf8);
//}
import "C"

import (
	"image"
	"unsafe"
)

func SavedSize() (image.Point, bool) {
	c := C.bentoSavedFrame()
	if c == nil {
		return image.Point{}, false
	}
	defer C.free(unsafe.Pointer(c))
	return parseFrameSize(C.GoString(c))
}

func Remember(view uintptr) {
	if view == 0 {
		return
	}
	C.bentoRememberFrame(C.CFTypeRef(view))
}
