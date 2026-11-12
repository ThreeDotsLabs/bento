//go:build darwin

package appearance

//#cgo CFLAGS: -x objective-c -fobjc-arc
//#cgo LDFLAGS: -framework Foundation
//#import <Foundation/Foundation.h>
//extern void bentoAppearanceChanged(void);
//static id bentoAppearanceObserver;
//static int bentoSystemDark(void) {
//	NSString *style = [[NSUserDefaults standardUserDefaults] stringForKey:@"AppleInterfaceStyle"];
//	return style != nil && [style caseInsensitiveCompare:@"Dark"] == NSOrderedSame;
//}
//static void bentoWatchAppearance(void) {
//	if (bentoAppearanceObserver != nil) {
//		return;
//	}
//	bentoAppearanceObserver = [[NSDistributedNotificationCenter defaultCenter]
//		addObserverForName:@"AppleInterfaceThemeChangedNotification"
//		object:nil
//		queue:nil
//		usingBlock:^(NSNotification *note) {
//			bentoAppearanceChanged();
//		}];
//}
import "C"

import "github.com/ThreeDotsLabs/bento/internal/crash"

func SystemDark() bool { return C.bentoSystemDark() != 0 }

func startWatching() { C.bentoWatchAppearance() }

//export bentoAppearanceChanged
func bentoAppearanceChanged() {
	defer crash.Recover("following the Mac's appearance")
	changed()
}
