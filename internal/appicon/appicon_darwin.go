//go:build darwin

package appicon

//#cgo CFLAGS: -x objective-c -fobjc-arc
//#cgo LDFLAGS: -framework AppKit
//#include <stdlib.h>
//#import <AppKit/AppKit.h>
//static void bentoSetIcon(const void *bytes, size_t len) {
//	NSData *data = [NSData dataWithBytes:bytes length:len];
//	dispatch_async(dispatch_get_main_queue(), ^{
//		NSImage *img = [[NSImage alloc] initWithData:data];
//		if (img != nil) {
//			[NSApp setApplicationIconImage:img];
//		}
//	});
//}
//static void bentoSetBadge(const char *text) {
//	NSString *label = text[0] == 0 ? nil : [NSString stringWithUTF8String:text];
//	dispatch_async(dispatch_get_main_queue(), ^{
//		NSApp.dockTile.badgeLabel = label;
//	});
//}
//static void bentoBounce(void) {
//	dispatch_async(dispatch_get_main_queue(), ^{
//		[NSApp requestUserAttention:NSInformationalRequest];
//	});
//}
import "C"

import "unsafe"

func badge(text string) {
	cs := C.CString(text)
	defer C.free(unsafe.Pointer(cs))
	C.bentoSetBadge(cs)
}

func set(png []byte) {
	if len(png) == 0 {
		return
	}
	C.bentoSetIcon(unsafe.Pointer(&png[0]), C.size_t(len(png)))
}

func bounce() { C.bentoBounce() }
