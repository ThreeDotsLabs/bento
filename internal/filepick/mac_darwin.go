//go:build darwin

package filepick

//#cgo CFLAGS: -x objective-c -fobjc-arc
//#cgo LDFLAGS: -framework AppKit
//#import <AppKit/AppKit.h>
//#include <stdlib.h>
//extern void bentoPicked(long id, char *path, int cancelled);
//static __weak NSWindow *bentoPickWindow;
//static void bentoPickWatch(CFTypeRef viewRef) {
//	NSView *view = (__bridge NSView *)viewRef;
//	dispatch_async(dispatch_get_main_queue(), ^{
//		bentoPickWindow = view.window;
//	});
//}
//static void bentoPick(long id, int folder, const char *start, const char *title, const char *button, int hidden) {
//	NSString *s = start != NULL ? [NSString stringWithUTF8String:start] : @"";
//	NSString *t = title != NULL ? [NSString stringWithUTF8String:title] : @"";
//	NSString *b = button != NULL ? [NSString stringWithUTF8String:button] : @"";
//	dispatch_async(dispatch_get_main_queue(), ^{
//		NSOpenPanel *p = [NSOpenPanel openPanel];
//		p.canChooseDirectories = folder != 0;
//		p.canChooseFiles = folder == 0;
//		p.allowsMultipleSelection = NO;
//		p.canCreateDirectories = folder != 0;
//		p.showsHiddenFiles = hidden != 0;
//		p.resolvesAliases = YES;
//		if (s.length > 0) {
//			p.directoryURL = [NSURL fileURLWithPath:s isDirectory:YES];
//		}
//		if (t.length > 0) {
//			p.message = t;
//		}
//		if (b.length > 0) {
//			p.prompt = b;
//		}
//		void (^finish)(NSModalResponse) = ^(NSModalResponse r) {
//			if (r == NSModalResponseOK && p.URL != nil) {
//				bentoPicked(id, (char *)p.URL.path.UTF8String, 0);
//			} else {
//				bentoPicked(id, NULL, 1);
//			}
//		};
//		NSWindow *w = bentoPickWindow;
//		if (w != nil && w.attachedSheet == nil) {
//			[p beginSheetModalForWindow:w completionHandler:finish];
//		} else {
//			finish([p runModal]);
//		}
//	});
//}
import "C"

import (
	"sync"
	"unsafe"
)

type Mac struct{}

func Watch(view uintptr) {
	if view != 0 {
		C.bentoPickWatch(C.CFTypeRef(view))
	}
}

func (Mac) Why() string { return "" }

var waiting = struct {
	sync.Mutex
	next int64
	done map[int64]func(string, error)
}{done: map[int64]func(string, error){}}

func (Mac) Pick(r Request, done func(string, error)) {
	waiting.Lock()
	waiting.next++
	id := waiting.next
	waiting.done[id] = done
	waiting.Unlock()
	cs, ct, cb := C.CString(r.Start), C.CString(r.Title), C.CString(r.Button)
	defer C.free(unsafe.Pointer(cs))
	defer C.free(unsafe.Pointer(ct))
	defer C.free(unsafe.Pointer(cb))
	folder, hidden := C.int(0), C.int(0)
	if r.Kind == Folder {
		folder = 1
	}
	if r.Hidden {
		hidden = 1
	}
	C.bentoPick(C.long(id), folder, cs, ct, cb, hidden)
}

func picked(id int64, path string, cancelled bool) {
	waiting.Lock()
	done := waiting.done[id]
	delete(waiting.done, id)
	waiting.Unlock()
	if done == nil {
		return
	}
	if cancelled {
		path = ""
	}
	done(path, nil)
}
