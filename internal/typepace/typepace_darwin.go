//go:build darwin

package typepace

//#cgo CFLAGS: -x objective-c -fobjc-arc
//#cgo LDFLAGS: -framework AppKit
//#import <AppKit/AppKit.h>
//#include <stdatomic.h>
//extern void bentoTypeSaw(double age, int fps);
//static __weak NSView *bentoTypeView;
//static id bentoTypeMonitor;
//static atomic_int bentoTypeAtOnce;
//static void bentoTypeSetAtOnce(int on) {
//	atomic_store(&bentoTypeAtOnce, on);
//}
//static void bentoTypeWatch(CFTypeRef viewRef) {
//	NSView *view = (__bridge NSView *)viewRef;
//	dispatch_async(dispatch_get_main_queue(), ^{
//		bentoTypeView = view;
//		if (bentoTypeMonitor != nil) {
//			return;
//		}
//		bentoTypeMonitor = [NSEvent addLocalMonitorForEventsMatchingMask:NSEventMaskKeyDown handler:^NSEvent *(NSEvent *event) {
//			NSView *v = bentoTypeView;
//			if (v == nil || event.window != v.window) {
//				return event;
//			}
//			bentoTypeSaw(NSProcessInfo.processInfo.systemUptime - event.timestamp, (int)v.window.screen.maximumFramesPerSecond);
//			if (atomic_load(&bentoTypeAtOnce)) {
//				[v setNeedsDisplay:YES];
//			}
//			return event;
//		}];
//	});
//}
//static void bentoTypeDrawNow(void) {
//	dispatch_async(dispatch_get_main_queue(), ^{
//		NSView *v = bentoTypeView;
//		if (v != nil) {
//			[v setNeedsDisplay:YES];
//		}
//	});
//}
import "C"

import (
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/runlog"
)

const maxLines = 20000

const keepLines = 20000

var (
	recorder = Recorder{Done: func(t Typing) {
		first.CompareAndSwap(nil, &t)
		select {
		case lines <- line(t):
		default:
		}
	}}
	lines   = make(chan string, 64)
	writing sync.Once
	first   atomic.Pointer[Typing]
)

func First() (Typing, bool) {
	if t := first.Load(); t != nil {
		return *t, true
	}
	return Typing{}, false
}

func Watch(fsys files.FS, view uintptr) {
	if view == 0 {
		return
	}
	writing.Do(func() {
		crash.Go("writing typing.jsonl", func() { write(fsys, logPath(fsys), lines) })
	})
	C.bentoTypeWatch(C.CFTypeRef(view))
}

func SetAtOnce(on bool) {
	n := C.int(0)
	if on {
		n = 1
	}
	C.bentoTypeSetAtOnce(n)
	recorder.SetAtOnce(on)
}

func Output() {
	if recorder.Output(time.Now()) {
		C.bentoTypeDrawNow()
	}
}

func SetQuiet(on bool) { recorder.SetQuiet(on) }

func FrameStart(now time.Time, to Target) { recorder.FrameStart(now, to) }
func FrameEnd(now time.Time)              { recorder.FrameEnd(now) }

func logPath(fsys files.FS) string {
	home, err := fsys.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "Library", "Logs", "bento", "typing.jsonl")
}

func write(fsys files.FS, path string, lines <-chan string) {
	runlog.Write(fsys, path, lines, maxLines, keepLines)
}
