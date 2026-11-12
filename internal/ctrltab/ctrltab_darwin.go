//go:build darwin

package ctrltab

//#cgo CFLAGS: -x objective-c -fobjc-arc
//#cgo LDFLAGS: -framework AppKit
//#import <AppKit/AppKit.h>
//static id bentoCtrlTabMonitor;
//static __weak NSView *bentoCtrlTabView;
//static void bentoInstallCtrlTab(CFTypeRef viewRef) {
//	bentoCtrlTabView = (__bridge NSView *)viewRef;
//	if (bentoCtrlTabMonitor != nil) {
//		return;
//	}
//	bentoCtrlTabMonitor = [NSEvent addLocalMonitorForEventsMatchingMask:NSEventMaskKeyDown handler:^NSEvent *(NSEvent *event) {
//		NSView *view = bentoCtrlTabView;
//		if (view == nil || event.window != view.window || event.keyCode != 48 || (event.modifierFlags & NSEventModifierFlagControl) == 0) {
//			return event;
//		}
//		[view keyDown:event];
//		return nil;
//	}];
//}
import "C"

func Install(view uintptr) {
	if view == 0 {
		return
	}
	C.bentoInstallCtrlTab(C.CFTypeRef(view))
}
