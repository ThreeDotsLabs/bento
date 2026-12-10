//go:build darwin

package closeguard

//#cgo CFLAGS: -x objective-c -fobjc-arc
//#cgo LDFLAGS: -framework AppKit
//#import <AppKit/AppKit.h>
//extern int bentoWindowMayClose(void);
//static __weak NSWindow *bentoGuarded;
//@interface NSWindow (BentoCloseGuard)
//@end
//@implementation NSWindow (BentoCloseGuard)
//- (BOOL)windowShouldClose:(id)sender {
//	if (self != bentoGuarded) {
//		return YES;
//	}
//	return bentoWindowMayClose() ? YES : NO;
//}
//@end
//static void bentoHideApp(void) {
//	dispatch_async(dispatch_get_main_queue(), ^{
//		[NSApp hide:nil];
//	});
//}
//static void bentoWakeApp(void) {
//	dispatch_async(dispatch_get_main_queue(), ^{
//		NSEvent *e = [NSEvent otherEventWithType:NSEventTypeApplicationDefined
//			location:NSZeroPoint
//			modifierFlags:0
//			timestamp:0
//			windowNumber:0
//			context:nil
//			subtype:0
//			data1:0
//			data2:0];
//		[NSApp postEvent:e atStart:NO];
//	});
//}
//static void bentoGuardClose(CFTypeRef viewRef) {
//	NSView *view = (__bridge NSView *)viewRef;
//	dispatch_async(dispatch_get_main_queue(), ^{
//		bentoGuarded = view.window;
//	});
//}
import "C"

const Supported = true

func guard(view uintptr) { C.bentoGuardClose(C.CFTypeRef(view)) }

const HidesApp = true

const ClosesLate = true

func hideApp() { C.bentoHideApp() }
func wakeApp() { C.bentoWakeApp() }
