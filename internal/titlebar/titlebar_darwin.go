//go:build darwin

package titlebar

//#cgo CFLAGS: -x objective-c -fobjc-arc
//#cgo LDFLAGS: -framework AppKit
//#import <AppKit/AppKit.h>
//#import <objc/message.h>
//#import <objc/runtime.h>
//extern int bentoInDragRegion(double x, double y);
//extern double bentoButtonsTop(double bar, double button);
//extern double bentoButtonsLeft(void);
//static id bentoMonitor;
//static double bentoBar;
//static BOOL bentoPlacing;
//static void bentoPlaceButtons(NSWindow *window) {
//	if (bentoPlacing || bentoBar <= 0 || (window.styleMask & NSWindowStyleMaskFullScreen) != 0) {
//		return;
//	}
//	NSButton *close = [window standardWindowButton:NSWindowCloseButton];
//	NSButton *mini = [window standardWindowButton:NSWindowMiniaturizeButton];
//	if (close.superview == nil || mini.superview != close.superview) {
//		return;
//	}
//	bentoPlacing = YES;
//	CGFloat height = window.frame.size.height;
//	CGFloat pitch = mini.frame.origin.x - close.frame.origin.x;
//	for (NSWindowButton btn = NSWindowCloseButton; btn <= NSWindowZoomButton; btn++) {
//		NSButton *button = [window standardWindowButton:btn];
//		NSView *bar = button.superview;
//		if (bar == nil) {
//			continue;
//		}
//		NSRect f = button.frame;
//		double top = bentoButtonsTop(bentoBar, f.size.height);
//		NSRect barInWindow = [bar convertRect:bar.bounds toView:nil];
//		CGFloat y = MAX(height - top - f.size.height, barInWindow.origin.y);
//		CGFloat x = bentoButtonsLeft() + (btn - NSWindowCloseButton) * pitch;
//		NSRect want = [bar convertRect:NSMakeRect(x, y, f.size.width, f.size.height) fromView:nil];
//		if (!NSEqualPoints(f.origin, want.origin)) {
//			[button setFrameOrigin:want.origin];
//		}
//	}
//	bentoPlacing = NO;
//}
//static void bentoBarLayout(id self, SEL _cmd) {
//	struct objc_super super = {self, class_getSuperclass(object_getClass(self))};
//	((void (*)(struct objc_super *, SEL))objc_msgSendSuper)(&super, _cmd);
//	NSWindow *window = ((NSView *)self).window;
//	if (window != nil) {
//		bentoPlaceButtons(window);
//	}
//}
//static void bentoKeepButtonsPlaced(NSWindow *window) {
//	NSView *bar = [window standardWindowButton:NSWindowCloseButton].superview;
//	if (bar == nil) {
//		return;
//	}
//	Class cls = object_getClass(bar);
//	if (class_getMethodImplementation(cls, @selector(layout)) == (IMP)bentoBarLayout) {
//		return;
//	}
//	NSString *name = [@"Bento_" stringByAppendingString:NSStringFromClass(cls)];
//	Class sub = NSClassFromString(name);
//	if (sub == nil) {
//		sub = objc_allocateClassPair(cls, name.UTF8String, 0);
//		if (sub == nil) {
//			return;
//		}
//		class_addMethod(sub, @selector(layout), (IMP)bentoBarLayout, "v@:");
//		objc_registerClassPair(sub);
//	}
//	object_setClass(bar, sub);
//}
//static void bentoDoubleClick(NSWindow *window) {
//	NSString *action = [[NSUserDefaults standardUserDefaults] stringForKey:@"AppleActionOnDoubleClick"];
//	if ([action isEqualToString:@"None"]) {
//		return;
//	}
//	if ([action isEqualToString:@"Minimize"]) {
//		[window performMiniaturize:nil];
//		return;
//	}
//	[window performZoom:nil];
//}
//static void bentoUnify(CFTypeRef viewRef, double r, double g, double b, int dark, double bar) {
//	NSView *view = (__bridge NSView *)viewRef;
//	dispatch_async(dispatch_get_main_queue(), ^{
//		NSWindow *window = view.window;
//		if (window == nil) {
//			return;
//		}
//		window.appearance = [NSAppearance appearanceNamed:dark ? NSAppearanceNameDarkAqua : NSAppearanceNameAqua];
//		window.backgroundColor = [NSColor colorWithSRGBRed:r green:g blue:b alpha:1];
//		window.titlebarAppearsTransparent = YES;
//		window.titleVisibility = NSWindowTitleHidden;
//		window.styleMask |= NSWindowStyleMaskFullSizeContentView;
//		for (NSWindowButton btn = NSWindowCloseButton; btn <= NSWindowZoomButton; btn++) {
//			[window standardWindowButton:btn].hidden = NO;
//		}
//		bentoBar = bar;
//		bentoKeepButtonsPlaced(window);
//		bentoPlaceButtons(window);
//		[window standardWindowButton:NSWindowCloseButton].superview.needsLayout = YES;
//		if (bentoMonitor != nil) {
//			return;
//		}
//		bentoMonitor = [NSEvent addLocalMonitorForEventsMatchingMask:NSEventMaskLeftMouseDown handler:^NSEvent *(NSEvent *event) {
//			NSWindow *w = event.window;
//			if (w == nil || event.clickCount != 2 || (w.styleMask & NSWindowStyleMaskFullScreen) != 0) {
//				return event;
//			}
//			NSView *content = w.contentView;
//			NSPoint p = [content convertPoint:event.locationInWindow fromView:nil];
//			double y = content.isFlipped ? p.y : content.bounds.size.height - p.y;
//			if (!bentoInDragRegion(p.x, y)) {
//				return event;
//			}
//			bentoDoubleClick(w);
//			return nil;
//		}];
//	});
//}
import "C"

import (
	"image"
	"image/color"
	"math"
	"slices"

	gioapp "gioui.org/app"
	"gioui.org/io/event"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/crash"
)

const Supported = true

func Unify(view uintptr, bg color.NRGBA, dark bool, bar unit.Dp) {
	if view == 0 {
		return
	}
	d := C.int(0)
	if dark {
		d = 1
	}
	C.bentoUnify(C.CFTypeRef(view), C.double(bg.R)/255, C.double(bg.G)/255, C.double(bg.B)/255, d, C.double(bar))
}

func ViewOf(e event.Event) (uintptr, bool) {
	v, ok := e.(gioapp.AppKitViewEvent)
	return v.View, ok
}

//export bentoInDragRegion
func bentoInDragRegion(x, y C.double) C.int {
	defer crash.Recover("finding where the title bar drags the window")
	if inDragRegion(image.Pt(int(x), int(y))) {
		return 1
	}
	return 0
}

//export bentoButtonsTop
func bentoButtonsTop(bar, button C.double) C.double {
	defer crash.Recover("placing the window buttons")
	return C.double(buttonsTop(unit.Dp(bar), float64(button)))
}

//export bentoButtonsLeft
func bentoButtonsLeft() C.double {
	defer crash.Recover("placing the window buttons")
	return buttonsLeft
}

const buttonsLeft = 12

func buttonsTop(bar unit.Dp, button float64) float64 {
	return math.Floor((float64(bar) - 1 - button) / 2)
}

func inDragRegion(p image.Point) bool {
	regions.Lock()
	defer regions.Unlock()
	return slices.ContainsFunc(regions.rects, p.In)
}
