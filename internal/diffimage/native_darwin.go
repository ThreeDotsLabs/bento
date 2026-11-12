//go:build darwin

package diffimage

//#cgo CFLAGS: -x objective-c -fobjc-arc
//#cgo LDFLAGS: -framework CoreFoundation -framework CoreGraphics -framework ImageIO -framework AppKit
//#import <AppKit/AppKit.h>
//#include <CoreFoundation/CoreFoundation.h>
//#include <CoreGraphics/CoreGraphics.h>
//#include <ImageIO/ImageIO.h>
//#include <stdint.h>
//#include <stdlib.h>
//static uint8_t *bentoDecode(const void *data, size_t len, int maxSide, int *w, int *h) {
//	CFDataRef d = CFDataCreateWithBytesNoCopy(NULL, data, (CFIndex)len, kCFAllocatorNull);
//	if (d == NULL) {
//		return NULL;
//	}
//	CGImageSourceRef src = CGImageSourceCreateWithData(d, NULL);
//	CFRelease(d);
//	if (src == NULL) {
//		return NULL;
//	}
//	size_t count = CGImageSourceGetCount(src), best = 0, bestWidth = 0;
//	for (size_t i = 0; i < count && i < 64; i++) {
//		CGImageRef one = CGImageSourceCreateImageAtIndex(src, i, NULL);
//		if (one == NULL) {
//			continue;
//		}
//		if (CGImageGetWidth(one) > bestWidth) {
//			best = i;
//			bestWidth = CGImageGetWidth(one);
//		}
//		CGImageRelease(one);
//	}
//	CFNumberRef side = CFNumberCreate(NULL, kCFNumberIntType, &maxSide);
//	const void *keys[] = {kCGImageSourceCreateThumbnailFromImageAlways, kCGImageSourceCreateThumbnailWithTransform, kCGImageSourceThumbnailMaxPixelSize};
//	const void *values[] = {kCFBooleanTrue, kCFBooleanTrue, side};
//	CFDictionaryRef opts = CFDictionaryCreate(NULL, keys, values, 3, &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
//	CGImageRef img = bestWidth > 0 ? CGImageSourceCreateThumbnailAtIndex(src, best, opts) : NULL;
//	CFRelease(opts);
//	CFRelease(side);
//	CFRelease(src);
//	if (img == NULL) {
//		return NULL;
//	}
//	*w = (int)CGImageGetWidth(img);
//	*h = (int)CGImageGetHeight(img);
//	uint8_t *px = calloc((size_t)*w * (size_t)*h, 4);
//	CGColorSpaceRef space = CGColorSpaceCreateWithName(kCGColorSpaceSRGB);
//	CGContextRef ctx = px == NULL ? NULL : CGBitmapContextCreate(px, *w, *h, 8, (size_t)*w * 4, space, kCGImageAlphaPremultipliedLast | kCGBitmapByteOrder32Big);
//	CGColorSpaceRelease(space);
//	if (ctx == NULL) {
//		free(px);
//		CGImageRelease(img);
//		return NULL;
//	}
//	CGContextDrawImage(ctx, CGRectMake(0, 0, *w, *h), img);
//	CGContextRelease(ctx);
//	CGImageRelease(img);
//	return px;
//}
//static uint8_t *bentoDrawSVG(const void *data, size_t len, int side, int *w, int *h, int *nw, int *nh) {
//	@autoreleasepool {
//		NSImage *img = [[NSImage alloc] initWithData:[NSData dataWithBytesNoCopy:(void *)data length:len freeWhenDone:NO]];
//		if (img == nil || img.size.width < 1 || img.size.height < 1) {
//			return NULL;
//		}
//		NSSize size = img.size;
//		*nw = (int)ceil(size.width);
//		*nh = (int)ceil(size.height);
//		CGFloat scale = side / MAX(size.width, size.height);
//		*w = MAX((int)round(size.width * scale), 1);
//		*h = MAX((int)round(size.height * scale), 1);
//		uint8_t *px = calloc((size_t)*w * (size_t)*h, 4);
//		CGColorSpaceRef space = CGColorSpaceCreateWithName(kCGColorSpaceSRGB);
//		CGContextRef ctx = px == NULL ? NULL : CGBitmapContextCreate(px, *w, *h, 8, (size_t)*w * 4, space, kCGImageAlphaPremultipliedLast | kCGBitmapByteOrder32Big);
//		CGColorSpaceRelease(space);
//		if (ctx == NULL) {
//			free(px);
//			return NULL;
//		}
//		NSGraphicsContext *before = NSGraphicsContext.currentContext;
//		NSGraphicsContext.currentContext = [NSGraphicsContext graphicsContextWithCGContext:ctx flipped:NO];
//		[img drawInRect:NSMakeRect(0, 0, *w, *h) fromRect:NSZeroRect operation:NSCompositingOperationCopy fraction:1];
//		NSGraphicsContext.currentContext = before;
//		CGContextRelease(ctx);
//		return px;
//	}
//}
import "C"

import (
	"errors"
	"image"
	"unsafe"
)

const svgSide = 2048

func decodeSVG(b []byte) (img image.Image, natural image.Point, err error) {
	if len(b) == 0 {
		return nil, image.Point{}, errors.New("empty file")
	}
	var w, h, nw, nh C.int
	px := C.bentoDrawSVG(unsafe.Pointer(&b[0]), C.size_t(len(b)), svgSide, &w, &h, &nw, &nh)
	if px == nil {
		return nil, image.Point{}, errors.New("not an SVG AppKit reads")
	}
	defer C.free(unsafe.Pointer(px))
	out := image.NewRGBA(image.Rect(0, 0, int(w), int(h)))
	copy(out.Pix, unsafe.Slice((*byte)(unsafe.Pointer(px)), len(out.Pix)))
	return out, image.Pt(int(nw), int(nh)), nil
}

const nativeMaxSide = 8192

func decodeNative(b []byte) (image.Image, error) {
	if len(b) == 0 {
		return nil, errors.New("empty file")
	}
	var w, h C.int
	px := C.bentoDecode(unsafe.Pointer(&b[0]), C.size_t(len(b)), nativeMaxSide, &w, &h)
	if px == nil {
		return nil, errors.New("not a picture ImageIO reads")
	}
	defer C.free(unsafe.Pointer(px))
	img := image.NewRGBA(image.Rect(0, 0, int(w), int(h)))
	copy(img.Pix, unsafe.Slice((*byte)(unsafe.Pointer(px)), len(img.Pix)))
	return img, nil
}
