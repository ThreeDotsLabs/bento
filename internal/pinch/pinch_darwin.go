//go:build darwin

package pinch

//#cgo CFLAGS: -x objective-c -fobjc-arc
//#cgo LDFLAGS: -framework AppKit
//#import <AppKit/AppKit.h>
//extern void bentoPinched(double magnification);
//static __weak NSView *bentoPinchView;
//static id bentoPinchMonitor;
//static void bentoPinchWatch(CFTypeRef viewRef) {
//	NSView *view = (__bridge NSView *)viewRef;
//	dispatch_async(dispatch_get_main_queue(), ^{
//		bentoPinchView = view;
//		if (bentoPinchMonitor != nil) {
//			return;
//		}
//		bentoPinchMonitor = [NSEvent addLocalMonitorForEventsMatchingMask:NSEventMaskMagnify handler:^NSEvent *(NSEvent *event) {
//			NSView *v = bentoPinchView;
//			if (v != nil && event.window == v.window && event.magnification != 0) {
//				bentoPinched(event.magnification);
//			}
//			return event;
//		}];
//	});
//}
import "C"

import (
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/crash"
)

var (
	mu   sync.Mutex
	sum  float64
	wake func()
)

func Watch(view uintptr, invalidate func()) {
	if view == 0 {
		return
	}
	mu.Lock()
	wake = invalidate
	mu.Unlock()
	C.bentoPinchWatch(C.CFTypeRef(view))
}

func Take() float32 {
	mu.Lock()
	defer mu.Unlock()
	s := sum
	sum = 0
	return float32(s)
}

func pinched(m float64) {
	mu.Lock()
	sum += m
	w := wake
	mu.Unlock()
	if w != nil {
		crash.Go("redrawing after a pinch", w)
	}
}
