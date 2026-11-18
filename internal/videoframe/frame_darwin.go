//go:build darwin

package videoframe

//#cgo CFLAGS: -x objective-c -fobjc-arc
//#cgo LDFLAGS: -framework Foundation -framework AVFoundation -framework CoreMedia -framework CoreGraphics
//#import <Foundation/Foundation.h>
//#import <AVFoundation/AVFoundation.h>
//#include <CoreGraphics/CoreGraphics.h>
//#include <stdint.h>
//#include <stdlib.h>
//static uint8_t *bentoVideoStill(const char *path, double atSeconds, int maxSide, int *w, int *h, double *seconds, char **err) {
//	@autoreleasepool {
//		NSURL *url = [NSURL fileURLWithPath:[NSString stringWithUTF8String:path]];
//		AVURLAsset *asset = [AVURLAsset URLAssetWithURL:url options:nil];
//		double length = CMTimeGetSeconds(asset.duration);
//		*seconds = isfinite(length) ? length : 0;
//		AVAssetImageGenerator *gen = [AVAssetImageGenerator assetImageGeneratorWithAsset:asset];
//		gen.appliesPreferredTrackTransform = YES;
//		gen.maximumSize = CGSizeMake(maxSide, maxSide);
//		gen.requestedTimeToleranceBefore = kCMTimePositiveInfinity;
//		gen.requestedTimeToleranceAfter = kCMTimePositiveInfinity;
//		double at = (*seconds > atSeconds) ? atSeconds : 0;
//		__block CGImageRef img = NULL;
//		__block NSString *msg = nil;
//		dispatch_semaphore_t got = dispatch_semaphore_create(0);
//		[gen generateCGImageAsynchronouslyForTime:CMTimeMakeWithSeconds(at, 600) completionHandler:^(CGImageRef one, CMTime actual, NSError *e) {
//			if (one != NULL) {
//				img = CGImageRetain(one);
//			} else {
//				msg = e ? e.localizedDescription : @"no picture in the video";
//			}
//			dispatch_semaphore_signal(got);
//		}];
//		if (dispatch_semaphore_wait(got, dispatch_time(DISPATCH_TIME_NOW, 20 * NSEC_PER_SEC)) != 0) {
//			*err = strdup("reading the video took longer than 20 s");
//			return NULL;
//		}
//		if (img == NULL) {
//			*err = strdup(msg.UTF8String);
//			return NULL;
//		}
//		size_t iw = CGImageGetWidth(img), ih = CGImageGetHeight(img);
//		uint8_t *px = calloc(iw * ih, 4);
//		CGColorSpaceRef cs = CGColorSpaceCreateDeviceRGB();
//		CGContextRef ctx = CGBitmapContextCreate(px, iw, ih, 8, iw * 4, cs, kCGImageAlphaPremultipliedLast | kCGBitmapByteOrder32Big);
//		CGColorSpaceRelease(cs);
//		if (ctx == NULL) {
//			CGImageRelease(img);
//			free(px);
//			*err = strdup("could not draw the frame");
//			return NULL;
//		}
//		CGContextDrawImage(ctx, CGRectMake(0, 0, iw, ih), img);
//		CGContextRelease(ctx);
//		CGImageRelease(img);
//		*w = (int)iw;
//		*h = (int)ih;
//		return px;
//	}
//}
import "C"

import (
	"errors"
	"image"
	"time"
	"unsafe"
)

func read(path string) (Frame, error) {
	cpath := C.CString(path)
	defer C.free(unsafe.Pointer(cpath))
	var w, h C.int
	var seconds C.double
	var cerr *C.char
	px := C.bentoVideoStill(cpath, C.double(StillAt.Seconds()), MaxSide, &w, &h, &seconds, &cerr)
	length := time.Duration(float64(seconds) * float64(time.Second))
	if px == nil {
		msg := "could not read the video"
		if cerr != nil {
			msg = C.GoString(cerr)
			C.free(unsafe.Pointer(cerr))
		}
		return Frame{Length: length}, errors.New(msg)
	}
	defer C.free(unsafe.Pointer(px))
	img := image.NewRGBA(image.Rect(0, 0, int(w), int(h)))
	copy(img.Pix, unsafe.Slice((*byte)(unsafe.Pointer(px)), len(img.Pix)))
	return Frame{Image: img, Length: length}, nil
}
