//go:build darwin

package display

//#cgo CFLAGS: -x objective-c -fobjc-arc
//#cgo LDFLAGS: -framework AppKit -framework CoreGraphics
//#import <AppKit/AppKit.h>
//#import <CoreGraphics/CoreGraphics.h>
//extern void bentoDisplayChanged(double widthMM, double widthPt, int builtIn, int hz);
//static __weak NSWindow *bentoDisplayWindow;
//static id bentoDisplayMoved;
//static id bentoDisplayParams;
//static void bentoReadDisplay(void) {
//	NSWindow *window = bentoDisplayWindow;
//	NSScreen *screen = window.screen;
//	if (screen == nil) {
//		return;
//	}
//	NSNumber *number = screen.deviceDescription[@"NSScreenNumber"];
//	int hz = 0;
//	if (@available(macOS 12.0, *)) {
//		hz = (int)screen.maximumFramesPerSecond;
//	}
//	if (number == nil) {
//		bentoDisplayChanged(0, 0, 0, hz);
//		return;
//	}
//	CGDirectDisplayID display = (CGDirectDisplayID)number.unsignedIntValue;
//	CGSize mm = CGDisplayScreenSize(display);
//	bentoDisplayChanged(mm.width, screen.frame.size.width, CGDisplayIsBuiltin(display) ? 1 : 0, hz);
//}
//static void bentoWatchDisplay(CFTypeRef viewRef) {
//	NSView *view = (__bridge NSView *)viewRef;
//	dispatch_async(dispatch_get_main_queue(), ^{
//		NSWindow *window = view.window;
//		if (window == nil) {
//			return;
//		}
//		NSNotificationCenter *center = [NSNotificationCenter defaultCenter];
//		if (window != bentoDisplayWindow) {
//			if (bentoDisplayMoved != nil) {
//				[center removeObserver:bentoDisplayMoved];
//			}
//			bentoDisplayWindow = window;
//			bentoDisplayMoved = [center addObserverForName:NSWindowDidChangeScreenNotification
//				object:window
//				queue:[NSOperationQueue mainQueue]
//				usingBlock:^(NSNotification *note) {
//					bentoReadDisplay();
//				}];
//		}
//		if (bentoDisplayParams == nil) {
//			bentoDisplayParams = [center addObserverForName:NSApplicationDidChangeScreenParametersNotification
//				object:nil
//				queue:[NSOperationQueue mainQueue]
//				usingBlock:^(NSNotification *note) {
//					bentoReadDisplay();
//				}];
//		}
//		bentoReadDisplay();
//	});
//}
import "C"

import "github.com/ThreeDotsLabs/bento/internal/crash"

func watch(view uintptr) {
	if view == 0 {
		return
	}
	C.bentoWatchDisplay(C.CFTypeRef(view))
}

//export bentoDisplayChanged
func bentoDisplayChanged(widthMM, widthPt C.double, builtIn, hz C.int) {
	defer crash.Recover("following the display")
	set(Info{WidthMM: float64(widthMM), WidthPt: float64(widthPt), BuiltIn: builtIn != 0, Hz: int(hz)})
}
