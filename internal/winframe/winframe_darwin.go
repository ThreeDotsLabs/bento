//go:build darwin

package winframe

//#cgo CFLAGS: -x objective-c -fobjc-arc
//#cgo LDFLAGS: -framework AppKit
//#import <AppKit/AppKit.h>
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
import "C"

func Remember(view uintptr) {
	if view == 0 {
		return
	}
	C.bentoRememberFrame(C.CFTypeRef(view))
}
