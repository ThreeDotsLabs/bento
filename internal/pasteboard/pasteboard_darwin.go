//go:build darwin

package pasteboard

//#cgo CFLAGS: -x objective-c -fobjc-arc
//#cgo LDFLAGS: -framework AppKit
//#import <AppKit/AppKit.h>
//#include <stdlib.h>
//#include <string.h>
//static void *bentoPasteboardPNG(size_t *len) {
//	@autoreleasepool {
//		NSPasteboard *pb = [NSPasteboard generalPasteboard];
//		NSData *png = [pb dataForType:NSPasteboardTypePNG];
//		if (png == nil) {
//			NSData *tiff = [pb dataForType:NSPasteboardTypeTIFF];
//			if (tiff != nil) {
//				NSBitmapImageRep *rep = [NSBitmapImageRep imageRepWithData:tiff];
//				png = [rep representationUsingType:NSBitmapImageFileTypePNG properties:@{}];
//			}
//		}
//		if (png == nil || png.length == 0) {
//			return NULL;
//		}
//		void *out = malloc(png.length);
//		if (out == NULL) {
//			return NULL;
//		}
//		memcpy(out, png.bytes, png.length);
//		*len = png.length;
//		return out;
//	}
//}
//static char *bentoPasteboardFiles(void) {
//	@autoreleasepool {
//		NSPasteboard *pb = [NSPasteboard generalPasteboard];
//		NSArray<NSURL *> *urls = [pb readObjectsForClasses:@[[NSURL class]]
//			options:@{NSPasteboardURLReadingFileURLsOnlyKey: @YES}];
//		if (urls.count == 0) {
//			return NULL;
//		}
//		NSMutableArray<NSString *> *paths = [NSMutableArray arrayWithCapacity:urls.count];
//		for (NSURL *u in urls) {
//			[paths addObject:u.path];
//		}
//		return strdup([[paths componentsJoinedByString:@"\n"] UTF8String]);
//	}
//}
//static void bentoPasteboardSetText(const char *text) {
//	@autoreleasepool {
//		NSPasteboard *pb = [NSPasteboard generalPasteboard];
//		[pb clearContents];
//		[pb setString:[NSString stringWithUTF8String:text] forType:NSPasteboardTypeString];
//	}
//}
import "C"

import (
	"strings"
	"unsafe"
)

type System = Mac

type Mac struct{}

func (Mac) Image() []byte {
	var n C.size_t
	p := C.bentoPasteboardPNG(&n)
	if p == nil {
		return nil
	}
	defer C.free(p)
	return C.GoBytes(p, C.int(n))
}

func (Mac) Files() []string {
	p := C.bentoPasteboardFiles()
	if p == nil {
		return nil
	}
	defer C.free(unsafe.Pointer(p))
	return strings.Split(C.GoString(p), "\n")
}

func (Mac) SetText(text string) {
	cs := C.CString(text)
	defer C.free(unsafe.Pointer(cs))
	C.bentoPasteboardSetText(cs)
}
