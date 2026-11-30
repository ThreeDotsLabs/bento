//go:build darwin

package scrollpace

//#cgo CFLAGS: -x objective-c -fobjc-arc
//#cgo LDFLAGS: -framework AppKit
//#import <AppKit/AppKit.h>
//#include <stdatomic.h>
//extern void bentoScrollSaw(double age);
//static __weak NSView *bentoScrollView;
//static id bentoScrollMonitor;
//static atomic_int bentoScrollAtOnce;
//static void bentoScrollSetAtOnce(int on) {
//	atomic_store(&bentoScrollAtOnce, on);
//}
//static void bentoScrollWatch(CFTypeRef viewRef) {
//	NSView *view = (__bridge NSView *)viewRef;
//	dispatch_async(dispatch_get_main_queue(), ^{
//		bentoScrollView = view;
//		if (bentoScrollMonitor != nil) {
//			return;
//		}
//		bentoScrollMonitor = [NSEvent addLocalMonitorForEventsMatchingMask:NSEventMaskScrollWheel handler:^NSEvent *(NSEvent *event) {
//			NSView *v = bentoScrollView;
//			if (v == nil || event.window != v.window || (event.scrollingDeltaX == 0 && event.scrollingDeltaY == 0)) {
//				return event;
//			}
//			bentoScrollSaw(NSProcessInfo.processInfo.systemUptime - event.timestamp);
//			if (atomic_load(&bentoScrollAtOnce)) {
//				[v setNeedsDisplay:YES];
//			}
//			return event;
//		}];
//	});
//}
import "C"

import (
	"path/filepath"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/runlog"
)

const maxLines = 20000

const keepLines = 20000

var (
	recorder = Recorder{Done: func(g Gesture) {
		select {
		case lines <- line(g):
		default:
		}
	}}
	lines   = make(chan string, 64)
	writing sync.Once
)

func Watch(fsys files.FS, view uintptr) {
	if view == 0 {
		return
	}
	writing.Do(func() {
		crash.Go("writing scroll.jsonl", func() { write(fsys, logPath(fsys), lines) })
	})
	C.bentoScrollWatch(C.CFTypeRef(view))
}

func SetAtOnce(on bool) {
	n := C.int(0)
	if on {
		n = 1
	}
	C.bentoScrollSetAtOnce(n)
	recorder.SetAtOnce(on)
}

func FrameStart(now time.Time)        { recorder.FrameStart(now) }
func FrameEnd(now time.Time, f Frame) { recorder.FrameEnd(now, f) }

func Focus(at time.Time, on bool) { recorder.Focus(at, on) }

func SetBuild(build string) {
	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	recorder.Build = build
}

func SetProbe(probe func() Counters) {
	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	recorder.Probe = probe
}

func logPath(fsys files.FS) string {
	home, err := fsys.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "Library", "Logs", "bento", "scroll.jsonl")
}

func write(fsys files.FS, path string, lines <-chan string) {
	runlog.Write(fsys, path, lines, maxLines, keepLines)
}
