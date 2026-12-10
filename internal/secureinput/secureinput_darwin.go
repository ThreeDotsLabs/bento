//go:build darwin && cgo

package secureinput

//#cgo CFLAGS: -x objective-c -fobjc-arc
//#cgo LDFLAGS: -framework AppKit -framework Carbon -framework ApplicationServices
//#import <AppKit/AppKit.h>
//#import <Carbon/Carbon.h>
//#import <ApplicationServices/ApplicationServices.h>
//#include <stdatomic.h>
//#include <string.h>
//#include <unistd.h>
//extern void bentoSecureChanged(void);
//static atomic_int bentoScreenAsleep;
//static atomic_int bentoSessionAway;
//static atomic_int bentoScreenLocked;
//static int bentoSecureWatching;
//static void bentoSecureObserve(NSNotificationCenter *nc, NSString *name, atomic_int *flag, int value) {
//	[nc addObserverForName:name object:nil queue:[NSOperationQueue mainQueue] usingBlock:^(NSNotification *note) {
//		atomic_store(flag, value);
//		bentoSecureChanged();
//	}];
//}
//static void bentoSecureWatch(void) {
//	dispatch_async(dispatch_get_main_queue(), ^{
//		if (bentoSecureWatching) {
//			return;
//		}
//		bentoSecureWatching = 1;
//		NSNotificationCenter *ws = [[NSWorkspace sharedWorkspace] notificationCenter];
//		bentoSecureObserve(ws, NSWorkspaceScreensDidSleepNotification, &bentoScreenAsleep, 1);
//		bentoSecureObserve(ws, NSWorkspaceScreensDidWakeNotification, &bentoScreenAsleep, 0);
//		bentoSecureObserve(ws, NSWorkspaceSessionDidResignActiveNotification, &bentoSessionAway, 1);
//		bentoSecureObserve(ws, NSWorkspaceSessionDidBecomeActiveNotification, &bentoSessionAway, 0);
//		NSNotificationCenter *dc = [NSDistributedNotificationCenter defaultCenter];
//		bentoSecureObserve(dc, @"com.apple.screenIsLocked", &bentoScreenLocked, 1);
//		bentoSecureObserve(dc, @"com.apple.screenIsUnlocked", &bentoScreenLocked, 0);
//	});
//}
//static int bentoSecureAway(void) {
//	return atomic_load(&bentoScreenAsleep) || atomic_load(&bentoSessionAway) || atomic_load(&bentoScreenLocked);
//}
//static void bentoOnMain(void (^f)(void)) {
//	if ([NSThread isMainThread]) {
//		f();
//		return;
//	}
//	dispatch_async(dispatch_get_main_queue(), f);
//}
//static void bentoSecureEnable(void) { bentoOnMain(^{ EnableSecureEventInput(); }); }
//static void bentoSecureDisable(void) { bentoOnMain(^{ DisableSecureEventInput(); }); }
//static void bentoSecureHolder(char *buf, int n) {
//	buf[0] = 0;
//	if (!IsSecureEventInputEnabled()) {
//		return;
//	}
//	CFDictionaryRef d = CGSessionCopyCurrentDictionary();
//	if (d == NULL) {
//		return;
//	}
//	int pid = 0;
//	CFNumberRef num = CFDictionaryGetValue(d, CFSTR("kCGSSessionSecureInputPID"));
//	if (num != NULL) {
//		CFNumberGetValue(num, kCFNumberIntType, &pid);
//	}
//	CFRelease(d);
//	if (pid <= 0 || pid == getpid()) {
//		return;
//	}
//	NSRunningApplication *app = [NSRunningApplication runningApplicationWithProcessIdentifier:pid];
//	NSString *name = app.localizedName;
//	if (name == nil) {
//		name = [NSString stringWithFormat:@"process %d", pid];
//	}
//	strlcpy(buf, name.UTF8String, n);
//}
import "C"

import "unsafe"

const Supported = true

type mac struct{}

func Mac(changed func()) System {
	watch.Lock()
	watch.changed = changed
	watch.Unlock()
	C.bentoSecureWatch()
	return mac{}
}

func (mac) Enable()    { C.bentoSecureEnable() }
func (mac) Disable()   { C.bentoSecureDisable() }
func (mac) Away() bool { return C.bentoSecureAway() != 0 }

func (mac) Holder() string {
	buf := make([]byte, 256)
	C.bentoSecureHolder((*C.char)(unsafe.Pointer(&buf[0])), C.int(len(buf)))
	return C.GoString((*C.char)(unsafe.Pointer(&buf[0])))
}
