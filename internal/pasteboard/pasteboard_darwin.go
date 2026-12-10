//go:build darwin

package pasteboard

//#cgo CFLAGS: -x objective-c -fobjc-arc
//#cgo LDFLAGS: -framework AppKit -framework ImageIO -framework CoreGraphics
//#import <AppKit/AppKit.h>
//#import <ImageIO/ImageIO.h>
//#include <stdlib.h>
//#include <string.h>
//static NSData *bentoPNGOf(NSPasteboardItem *it) {
//	NSData *png = [it dataForType:NSPasteboardTypePNG];
//	if (png == nil) {
//		NSData *tiff = [it dataForType:NSPasteboardTypeTIFF];
//		if (tiff != nil) {
//			NSBitmapImageRep *rep = [NSBitmapImageRep imageRepWithData:tiff];
//			png = [rep representationUsingType:NSBitmapImageFileTypePNG properties:@{}];
//		}
//	}
//	return png.length > 0 ? png : nil;
//}
//typedef struct { void *p; size_t n; } bentoBuf;
//static bentoBuf bentoOut(NSData *d) {
//	bentoBuf b = {NULL, 0};
//	if (d == nil || d.length == 0) {
//		return b;
//	}
//	b.p = malloc(d.length);
//	if (b.p == NULL) {
//		return b;
//	}
//	memcpy(b.p, d.bytes, d.length);
//	b.n = d.length;
//	return b;
//}
//static bentoBuf *bentoPasteboardImages(int *count) {
//	@autoreleasepool {
//		NSArray<NSPasteboardItem *> *items = [[NSPasteboard generalPasteboard] pasteboardItems];
//		*count = 0;
//		if (items.count == 0) {
//			return NULL;
//		}
//		bentoBuf *out = calloc(items.count, sizeof(bentoBuf));
//		if (out == NULL) {
//			return NULL;
//		}
//		for (NSPasteboardItem *it in items) {
//			if ([it.types containsObject:NSPasteboardTypeFileURL]) {
//				continue;
//			}
//			bentoBuf b = bentoOut(bentoPNGOf(it));
//			if (b.p != NULL) {
//				out[(*count)++] = b;
//			}
//		}
//		return out;
//	}
//}
//static NSData *bentoEncode(CGImageRef img, int jpeg) {
//	NSMutableData *data = [NSMutableData data];
//	CFStringRef type = jpeg ? CFSTR("public.jpeg") : CFSTR("public.png");
//	CGImageDestinationRef dst = CGImageDestinationCreateWithData((__bridge CFMutableDataRef)data, type, 1, NULL);
//	if (dst == NULL) {
//		return nil;
//	}
//	NSDictionary *props = jpeg ? @{(__bridge NSString *)kCGImageDestinationLossyCompressionQuality: @0.9} : @{};
//	CGImageDestinationAddImage(dst, img, (__bridge CFDictionaryRef)props);
//	BOOL ok = CGImageDestinationFinalize(dst);
//	CFRelease(dst);
//	return ok ? data : nil;
//}
//static bentoBuf bentoConvert(const char *path, int jpeg, int maxPx) {
//	@autoreleasepool {
//		NSURL *url = [NSURL fileURLWithPath:[NSString stringWithUTF8String:path]];
//		bentoBuf none = {NULL, 0};
//		CGImageSourceRef src = CGImageSourceCreateWithURL((__bridge CFURLRef)url, NULL);
//		if (src == NULL) {
//			return none;
//		}
//		NSDictionary *opts = @{
//			(__bridge NSString *)kCGImageSourceCreateThumbnailFromImageAlways: @YES,
//			(__bridge NSString *)kCGImageSourceCreateThumbnailWithTransform: @YES,
//			(__bridge NSString *)kCGImageSourceThumbnailMaxPixelSize: @(maxPx),
//		};
//		CGImageRef img = CGImageSourceCreateThumbnailAtIndex(src, 0, (__bridge CFDictionaryRef)opts);
//		CFRelease(src);
//		if (img == NULL) {
//			return none;
//		}
//		NSData *out = bentoEncode(img, jpeg);
//		CGImageRelease(img);
//		return bentoOut(out);
//	}
//}
//static int bentoPDFPages(const char *path) {
//	@autoreleasepool {
//		NSURL *url = [NSURL fileURLWithPath:[NSString stringWithUTF8String:path]];
//		CGPDFDocumentRef doc = CGPDFDocumentCreateWithURL((__bridge CFURLRef)url);
//		if (doc == NULL) {
//			return -1;
//		}
//		int n = (int)CGPDFDocumentGetNumberOfPages(doc);
//		CGPDFDocumentRelease(doc);
//		return n;
//	}
//}
//static bentoBuf bentoPDFPage(const char *path, int n, int maxPx) {
//	@autoreleasepool {
//		bentoBuf none = {NULL, 0};
//		NSURL *url = [NSURL fileURLWithPath:[NSString stringWithUTF8String:path]];
//		CGPDFDocumentRef doc = CGPDFDocumentCreateWithURL((__bridge CFURLRef)url);
//		if (doc == NULL) {
//			return none;
//		}
//		CGPDFPageRef page = CGPDFDocumentGetPage(doc, n);
//		if (page == NULL) {
//			CGPDFDocumentRelease(doc);
//			return none;
//		}
//		CGRect box = CGPDFPageGetBoxRect(page, kCGPDFCropBox);
//		int rot = CGPDFPageGetRotationAngle(page) % 180 != 0;
//		CGFloat w = rot ? box.size.height : box.size.width, h = rot ? box.size.width : box.size.height;
//		CGFloat scale = maxPx / MAX(w, h);
//		size_t pw = (size_t)(w * scale), ph = (size_t)(h * scale);
//		CGColorSpaceRef cs = CGColorSpaceCreateDeviceRGB();
//		CGContextRef ctx = CGBitmapContextCreate(NULL, pw, ph, 8, 0, cs, (CGBitmapInfo)kCGImageAlphaNoneSkipLast);
//		CGColorSpaceRelease(cs);
//		if (ctx == NULL) {
//			CGPDFDocumentRelease(doc);
//			return none;
//		}
//		CGContextSetRGBFillColor(ctx, 1, 1, 1, 1);
//		CGContextFillRect(ctx, CGRectMake(0, 0, pw, ph));
//		CGAffineTransform t = CGPDFPageGetDrawingTransform(page, kCGPDFCropBox, CGRectMake(0, 0, pw, ph), 0, true);
//		CGContextConcatCTM(ctx, t);
//		CGContextDrawPDFPage(ctx, page);
//		CGImageRef img = CGBitmapContextCreateImage(ctx);
//		CGContextRelease(ctx);
//		CGPDFDocumentRelease(doc);
//		if (img == NULL) {
//			return none;
//		}
//		NSData *out = bentoEncode(img, 0);
//		CGImageRelease(img);
//		return bentoOut(out);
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
//static long bentoPasteboardSetFiles(const char *paths, const char *text) {
//	@autoreleasepool {
//		NSPasteboard *pb = [NSPasteboard generalPasteboard];
//		[pb clearContents];
//		NSMutableArray<NSPasteboardItem *> *items = [NSMutableArray array];
//		for (NSString *p in [[NSString stringWithUTF8String:paths] componentsSeparatedByString:@"\n"]) {
//			if (p.length == 0) {
//				continue;
//			}
//			NSPasteboardItem *it = [[NSPasteboardItem alloc] init];
//			[it setString:[[NSURL fileURLWithPath:p] absoluteString] forType:NSPasteboardTypeFileURL];
//			if (items.count == 0) {
//				[it setString:[NSString stringWithUTF8String:text] forType:NSPasteboardTypeString];
//			}
//			[items addObject:it];
//		}
//		[pb writeObjects:items];
//		return (long)pb.changeCount;
//	}
//}
//static long bentoPasteboardChangeCount(void) {
//	return (long)[NSPasteboard generalPasteboard].changeCount;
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
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unsafe"
)

type System = Mac

type Mac struct{}

func (Mac) Images() [][]byte {
	var n C.int
	bufs := C.bentoPasteboardImages(&n)
	if bufs == nil {
		return nil
	}
	defer C.free(unsafe.Pointer(bufs))
	list := unsafe.Slice(bufs, int(n))
	out := make([][]byte, 0, len(list))
	for _, b := range list {
		out = append(out, C.GoBytes(b.p, C.int(b.n)))
		C.free(b.p)
	}
	return out
}

func (Mac) Converts(ext string) bool {
	return slices.Contains(convertible, strings.ToLower(ext))
}

func (Mac) Picture(path string) ([]byte, string, error) {
	ext := ".png"
	if PhotoType(path) {
		ext = ".jpg"
	}
	cs := C.CString(path)
	defer C.free(unsafe.Pointer(cs))
	b := C.bentoConvert(cs, C.int(boolInt(ext == ".jpg")), C.int(MaxPicturePx))
	if b.p == nil {
		return nil, "", fmt.Errorf("%s couldn't be read as a picture", filepath.Base(path))
	}
	defer C.free(b.p)
	return C.GoBytes(b.p, C.int(b.n)), ext, nil
}

func (Mac) PDFPageCount(path string) (int, error) {
	cs := C.CString(path)
	defer C.free(unsafe.Pointer(cs))
	n := int(C.bentoPDFPages(cs))
	if n < 0 {
		return 0, fmt.Errorf("%s couldn't be read as a PDF", filepath.Base(path))
	}
	return n, nil
}

func (m Mac) PDFPages(path string, max int) ([][]byte, error) {
	n, err := m.PDFPageCount(path)
	if err != nil {
		return nil, err
	}
	cs := C.CString(path)
	defer C.free(unsafe.Pointer(cs))
	var out [][]byte
	for i := 1; i <= n && i <= max; i++ {
		b := C.bentoPDFPage(cs, C.int(i), C.int(MaxPicturePx))
		if b.p == nil {
			return nil, fmt.Errorf("page %d of %s couldn't be drawn", i, filepath.Base(path))
		}
		out = append(out, C.GoBytes(b.p, C.int(b.n)))
		C.free(b.p)
	}
	return out, nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (Mac) Files() []string {
	p := C.bentoPasteboardFiles()
	if p == nil {
		return nil
	}
	defer C.free(unsafe.Pointer(p))
	return strings.Split(C.GoString(p), "\n")
}

func (Mac) SetFiles(paths []string, text string) int {
	cp, ct := C.CString(strings.Join(paths, "\n")), C.CString(text)
	defer C.free(unsafe.Pointer(cp))
	defer C.free(unsafe.Pointer(ct))
	return int(C.bentoPasteboardSetFiles(cp, ct))
}

func (Mac) ChangeCount() int { return int(C.bentoPasteboardChangeCount()) }

func (Mac) SetText(text string) {
	cs := C.CString(text)
	defer C.free(unsafe.Pointer(cs))
	C.bentoPasteboardSetText(cs)
}
