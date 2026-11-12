//go:build darwin

package appearance

//#cgo CFLAGS: -x objective-c -fobjc-arc
//#cgo LDFLAGS: -framework AppKit
//#import <AppKit/AppKit.h>
//#include <stdatomic.h>
//extern void bentoAccessChanged(void);
//static atomic_int bentoReduceMotion;
//static atomic_int bentoIncreaseContrast;
//static atomic_long bentoDoubleClickMs;
//static id bentoAccessObserver;
//static id bentoActiveObserver;
//static void bentoReadAccess(void) {
//	NSWorkspace *ws = [NSWorkspace sharedWorkspace];
//	atomic_store(&bentoReduceMotion, ws.accessibilityDisplayShouldReduceMotion ? 1 : 0);
//	atomic_store(&bentoIncreaseContrast, ws.accessibilityDisplayShouldIncreaseContrast ? 1 : 0);
//	atomic_store(&bentoDoubleClickMs, (long)(NSEvent.doubleClickInterval * 1000.0));
//}
//static void bentoWatchAccess(void) {
//	dispatch_async(dispatch_get_main_queue(), ^{
//		bentoReadAccess();
//		bentoAccessChanged();
//		if (bentoAccessObserver != nil) {
//			return;
//		}
//		bentoAccessObserver = [[[NSWorkspace sharedWorkspace] notificationCenter]
//			addObserverForName:NSWorkspaceAccessibilityDisplayOptionsDidChangeNotification
//			object:nil
//			queue:[NSOperationQueue mainQueue]
//			usingBlock:^(NSNotification *note) {
//				bentoReadAccess();
//				bentoAccessChanged();
//			}];
//		bentoActiveObserver = [[NSNotificationCenter defaultCenter]
//			addObserverForName:NSApplicationDidBecomeActiveNotification
//			object:nil
//			queue:[NSOperationQueue mainQueue]
//			usingBlock:^(NSNotification *note) {
//				bentoReadAccess();
//				bentoAccessChanged();
//			}];
//	});
//}
//static int bentoGetReduceMotion(void) { return atomic_load(&bentoReduceMotion); }
//static int bentoGetIncreaseContrast(void) { return atomic_load(&bentoIncreaseContrast); }
//static long bentoGetDoubleClickMs(void) { return atomic_load(&bentoDoubleClickMs); }
import "C"

import "github.com/ThreeDotsLabs/bento/internal/crash"

import "time"

func Accessibility() System {
	return System{
		ReduceMotion:     C.bentoGetReduceMotion() != 0,
		IncreaseContrast: C.bentoGetIncreaseContrast() != 0,
		DoubleClick:      time.Duration(C.bentoGetDoubleClickMs()) * time.Millisecond,
	}
}

func startWatchingAccess() { C.bentoWatchAccess() }

//export bentoAccessChanged
func bentoAccessChanged() {
	defer crash.Recover("following the accessibility settings")
	accessChanged()
}
