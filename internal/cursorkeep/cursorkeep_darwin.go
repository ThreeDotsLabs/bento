//go:build darwin

package cursorkeep

//#cgo CFLAGS: -x objective-c -fobjc-arc
//#cgo LDFLAGS: -framework AppKit
//#import <AppKit/AppKit.h>
//extern int bentoCursorWanted(void);
//extern void bentoCursorPutBack(int onScreen, int after, int ms);
//static __weak NSView *bentoCursorView;
//static id bentoCursorMonitor;
//static BOOL bentoCursorPending;
//static int bentoCursorAfter;
//static NSTimeInterval bentoCursorAfterAt;
//static NSTimeInterval bentoCursorLooked;
//static NSCursor *bentoCursorFor(int shape) {
//	switch (shape) {
//	case 1: return NSCursor.IBeamCursor;
//	case 2: return NSCursor.pointingHandCursor;
//	case 3: return NSCursor.resizeLeftRightCursor;
//	case 4: return NSCursor.resizeUpDownCursor;
//	case 5: return NSCursor.openHandCursor;
//	case 6: return NSCursor.closedHandCursor;
//	}
//	return nil;
//}
//static BOOL bentoCursorIsArrow(NSCursor *c) {
//	NSCursor *arrow = NSCursor.arrowCursor;
//	return c != nil && NSEqualSizes(c.image.size, arrow.image.size) && NSEqualPoints(c.hotSpot, arrow.hotSpot);
//}
//static void bentoCursorCheck(void) {
//	bentoCursorPending = NO;
//	NSCursor *want = bentoCursorFor(bentoCursorWanted());
//	if (want == nil) {
//		return;
//	}
//	NSView *view = bentoCursorView;
//	NSWindow *window = view.window;
//	if (window == nil || !window.isKeyWindow || !NSApp.isActive) {
//		return;
//	}
//	NSPoint p = [view convertPoint:window.mouseLocationOutsideOfEventStream fromView:nil];
//	if (!NSPointInRect(p, view.bounds)) {
//		return;
//	}
//	NSTimeInterval now = NSProcessInfo.processInfo.systemUptime;
//	int onScreen = 0;
//	if (NSCursor.currentCursor != NSCursor.arrowCursor) {
//		if (now - bentoCursorLooked < 0.2) {
//			return;
//		}
//		bentoCursorLooked = now;
//		if (NSCursor.currentCursor != want || !bentoCursorIsArrow(NSCursor.currentSystemCursor)) {
//			return;
//		}
//		onScreen = 1;
//		[NSCursor.arrowCursor set];
//	}
//	[want set];
//	int ms = bentoCursorAfter == 0 ? 0 : (int)((now - bentoCursorAfterAt) * 1000);
//	bentoCursorPutBack(onScreen, bentoCursorAfter, ms);
//	bentoCursorAfter = 0;
//}
//static void bentoCursorSoon(void) {
//	if (bentoCursorPending) {
//		return;
//	}
//	bentoCursorPending = YES;
//	dispatch_async(dispatch_get_main_queue(), ^{
//		bentoCursorCheck();
//	});
//}
//static void bentoCursorSaw(int after) {
//	if (after != 0) {
//		bentoCursorAfter = after;
//		bentoCursorAfterAt = NSProcessInfo.processInfo.systemUptime;
//	}
//	bentoCursorSoon();
//}
//static void bentoCursorKeep(CFTypeRef viewRef) {
//	NSView *view = (__bridge NSView *)viewRef;
//	dispatch_async(dispatch_get_main_queue(), ^{
//		bentoCursorView = view;
//		if (bentoCursorMonitor != nil) {
//			return;
//		}
//		NSEventMask mask = NSEventMaskMouseMoved | NSEventMaskLeftMouseDown | NSEventMaskLeftMouseUp |
//			NSEventMaskRightMouseUp | NSEventMaskKeyDown | NSEventMaskFlagsChanged | NSEventMaskScrollWheel;
//		bentoCursorMonitor = [NSEvent addLocalMonitorForEventsMatchingMask:mask handler:^NSEvent *(NSEvent *event) {
//			switch (event.type) {
//			case NSEventTypeKeyDown:
//			case NSEventTypeFlagsChanged:
//				bentoCursorSaw(1);
//				break;
//			case NSEventTypeLeftMouseDown:
//			case NSEventTypeLeftMouseUp:
//			case NSEventTypeRightMouseUp:
//				bentoCursorSaw(2);
//				break;
//			case NSEventTypeScrollWheel:
//				bentoCursorSaw(3);
//				break;
//			default:
//				bentoCursorSaw(0);
//			}
//			return event;
//		}];
//		[NSNotificationCenter.defaultCenter addObserverForName:NSWindowDidBecomeKeyNotification object:nil queue:NSOperationQueue.mainQueue usingBlock:^(NSNotification *note) {
//			bentoCursorSaw(4);
//			dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(0.15 * NSEC_PER_SEC)), dispatch_get_main_queue(), ^{
//				bentoCursorCheck();
//			});
//		}];
//	});
//}
import "C"

import (
	"log"
	"path/filepath"

	gioapp "gioui.org/app"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

const maxLines = 500

func Keep(fsys files.FS, w *gioapp.Window, view uintptr) {
	if view == 0 {
		return
	}
	if shape.Load() == nil {
		p, ok := shapeOf(w)
		if !ok {
			log.Printf("cursorkeep: Gio's window no longer has the shape it set; the pointer is left to macOS")
			return
		}
		shape.Store(p)
		crash.Go("writing cursor.log", func() { write(fsys, logPath(fsys), lines) })
	}
	C.bentoCursorKeep(C.CFTypeRef(view))
}

func logPath(fsys files.FS) string {
	home, err := fsys.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "Library", "Logs", "bento", "cursor.log")
}

func write(fsys files.FS, path string, lines <-chan string) {
	var f files.File
	if path != "" {
		if err := fsys.MkdirAll(filepath.Dir(path), 0o755); err == nil {
			f, _ = fsys.Create(path)
		}
	}
	if f != nil {
		defer f.Close()
	}
	for n := 0; n < maxLines; n++ {
		l := <-lines
		if f == nil {
			continue
		}
		if _, err := f.WriteString(l); err != nil {
			log.Printf("cursorkeep: %v", err)
			return
		}
	}
}
