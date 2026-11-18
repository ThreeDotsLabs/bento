//go:build darwin

package videoplay

//#cgo CFLAGS: -x objective-c -fobjc-arc
//#cgo LDFLAGS: -framework Foundation -framework AVFoundation -framework CoreMedia -framework CoreVideo -framework CoreGraphics
//#import <Foundation/Foundation.h>
//#import <AVFoundation/AVFoundation.h>
//#import <CoreVideo/CoreVideo.h>
//#include <math.h>
//#include <stdint.h>
//#include <stdlib.h>
//#include <string.h>
//#include <unistd.h>
//@interface BentoPlayer : NSObject
//@property(strong) AVPlayer *player;
//@property(strong) AVPlayerItem *item;
//@property(strong) AVPlayerItemVideoOutput *output;
//@property(strong) id endObserver;
//@property(atomic) BOOL ended;
//@property BOOL seeking;
//@property double seekTarget;
//@property uint64_t seekGen;
//@property int ta, tb, tc, td;
//@property CVPixelBufferRef pending;
//@end
//@implementation BentoPlayer
//@end
//static BentoPlayer *bentoPlayerOf(uintptr_t h) { return (__bridge BentoPlayer *)(void *)h; }
//static int bentoUnit(CGFloat v) { return v > 0.5 ? 1 : (v < -0.5 ? -1 : 0); }
//static long bentoWait(dispatch_semaphore_t s, double seconds) {
//	return dispatch_semaphore_wait(s, dispatch_time(DISPATCH_TIME_NOW, (int64_t)(seconds * NSEC_PER_SEC)));
//}
//static void bentoPlayerSeekTo(BentoPlayer *bp, CMTime t) {
//	uint64_t gen;
//	@synchronized(bp) {
//		bp.seekGen++;
//		gen = bp.seekGen;
//		bp.seeking = YES;
//		bp.seekTarget = CMTimeGetSeconds(t);
//	}
//	__weak BentoPlayer *weak = bp;
//	[bp.player seekToTime:t toleranceBefore:kCMTimeZero toleranceAfter:kCMTimeZero completionHandler:^(BOOL finished) {
//		BentoPlayer *p = weak;
//		if (p == nil) {
//			return;
//		}
//		@synchronized(p) {
//			if (p.seekGen == gen) {
//				p.seeking = NO;
//			}
//		}
//	}];
//}
//static uintptr_t bentoPlayerOpen(const char *path, int maxSide, double *seconds, char **err) {
//	@autoreleasepool {
//		NSURL *url = [NSURL fileURLWithPath:[NSString stringWithUTF8String:path]];
//		AVURLAsset *asset = [AVURLAsset URLAssetWithURL:url options:nil];
//		dispatch_semaphore_t loaded = dispatch_semaphore_create(0);
//		[asset loadValuesAsynchronouslyForKeys:@[@"tracks", @"duration"] completionHandler:^{
//			dispatch_semaphore_signal(loaded);
//		}];
//		if (bentoWait(loaded, 20) != 0) {
//			[asset cancelLoading];
//			*err = strdup("opening the video took longer than 20 s");
//			return 0;
//		}
//		NSError *e = nil;
//		if ([asset statusOfValueForKey:@"tracks" error:&e] != AVKeyValueStatusLoaded) {
//			*err = strdup(e ? e.localizedDescription.UTF8String : "could not read the video");
//			return 0;
//		}
//		__block AVAssetTrack *track = nil;
//		dispatch_semaphore_t found = dispatch_semaphore_create(0);
//		[asset loadTracksWithMediaType:AVMediaTypeVideo completionHandler:^(NSArray<AVAssetTrack *> *tracks, NSError *te) {
//			track = tracks.firstObject;
//			dispatch_semaphore_signal(found);
//		}];
//		if (bentoWait(found, 20) != 0) {
//			*err = strdup("opening the video took longer than 20 s");
//			return 0;
//		}
//		if (track == nil) {
//			*err = strdup("no picture in the video");
//			return 0;
//		}
//		double length = CMTimeGetSeconds(asset.duration);
//		*seconds = isfinite(length) ? length : 0;
//		BentoPlayer *bp = [BentoPlayer new];
//		CGAffineTransform t = track.preferredTransform;
//		bp.ta = bentoUnit(t.a); bp.tb = bentoUnit(t.b); bp.tc = bentoUnit(t.c); bp.td = bentoUnit(t.d);
//		BOOL quarter = (bp.ta != 0 && bp.tb == 0 && bp.tc == 0 && bp.td != 0) || (bp.ta == 0 && bp.tb != 0 && bp.tc != 0 && bp.td == 0);
//		if (!quarter) {
//			bp.ta = 1; bp.tb = 0; bp.tc = 0; bp.td = 1;
//		}
//		CGSize nat = track.naturalSize;
//		double w = fabs(nat.width), h = fabs(nat.height);
//		double scale = fmax(w, h) > maxSide ? maxSide / fmax(w, h) : 1;
//		int ow = (int)lround(w * scale), oh = (int)lround(h * scale);
//		NSMutableDictionary *attrs = [NSMutableDictionary dictionaryWithDictionary:@{
//			(id)kCVPixelBufferPixelFormatTypeKey: @(kCVPixelFormatType_32BGRA),
//		}];
//		if (ow > 0 && oh > 0) {
//			attrs[(id)kCVPixelBufferWidthKey] = @(ow);
//			attrs[(id)kCVPixelBufferHeightKey] = @(oh);
//		}
//		bp.output = [[AVPlayerItemVideoOutput alloc] initWithPixelBufferAttributes:attrs];
//		bp.item = [AVPlayerItem playerItemWithAsset:asset];
//		[bp.item addOutput:bp.output];
//		bp.player = [AVPlayer playerWithPlayerItem:bp.item];
//		bp.player.actionAtItemEnd = AVPlayerActionAtItemEndPause;
//		__weak BentoPlayer *weak = bp;
//		bp.endObserver = [[NSNotificationCenter defaultCenter] addObserverForName:AVPlayerItemDidPlayToEndTimeNotification object:bp.item queue:nil usingBlock:^(NSNotification *n) {
//			weak.ended = YES;
//		}];
//		for (int i = 0; bp.item.status == AVPlayerItemStatusUnknown; i++) {
//			if (i >= 4000) {
//				*err = strdup("opening the video took longer than 20 s");
//				[[NSNotificationCenter defaultCenter] removeObserver:bp.endObserver];
//				return 0;
//			}
//			usleep(5000);
//		}
//		if (bp.item.status == AVPlayerItemStatusFailed) {
//			NSError *fe = bp.item.error;
//			*err = strdup(fe ? fe.localizedDescription.UTF8String : "could not play the video");
//			[[NSNotificationCenter defaultCenter] removeObserver:bp.endObserver];
//			return 0;
//		}
//		dispatch_semaphore_t sought = dispatch_semaphore_create(0);
//		[bp.player seekToTime:kCMTimeZero toleranceBefore:kCMTimeZero toleranceAfter:kCMTimeZero completionHandler:^(BOOL finished) {
//			dispatch_semaphore_signal(sought);
//		}];
//		bentoWait(sought, 5);
//		for (int i = 0; i < 400 && ![bp.output hasNewPixelBufferForItemTime:bp.item.currentTime]; i++) {
//			usleep(5000);
//		}
//		return (uintptr_t)CFBridgingRetain(bp);
//	}
//}
//static void bentoPlayerPlay(uintptr_t h) {
//	@autoreleasepool {
//		BentoPlayer *bp = bentoPlayerOf(h);
//		CMTime d = bp.item.duration;
//		BOOL atEnd = CMTIME_IS_NUMERIC(d) && CMTimeCompare(bp.item.currentTime, d) >= 0;
//		if (bp.ended || atEnd) {
//			bp.ended = NO;
//			bentoPlayerSeekTo(bp, kCMTimeZero);
//		}
//		[bp.player play];
//	}
//}
//static void bentoPlayerPause(uintptr_t h) {
//	@autoreleasepool {
//		[bentoPlayerOf(h).player pause];
//	}
//}
//static int bentoPlayerPlaying(uintptr_t h) {
//	@autoreleasepool {
//		return bentoPlayerOf(h).player.rate != 0;
//	}
//}
//static void bentoPlayerSeek(uintptr_t h, double seconds) {
//	@autoreleasepool {
//		BentoPlayer *bp = bentoPlayerOf(h);
//		bp.ended = NO;
//		bentoPlayerSeekTo(bp, CMTimeMakeWithSeconds(seconds, 600));
//	}
//}
//static double bentoPlayerPosition(uintptr_t h) {
//	@autoreleasepool {
//		BentoPlayer *bp = bentoPlayerOf(h);
//		@synchronized(bp) {
//			if (bp.seeking) {
//				return bp.seekTarget;
//			}
//		}
//		double s = CMTimeGetSeconds(bp.player.currentTime);
//		return isfinite(s) ? s : 0;
//	}
//}
//static int bentoPlayerEnded(uintptr_t h) { return bentoPlayerOf(h).ended; }
//static void bentoPlayerSetMuted(uintptr_t h, int muted) {
//	@autoreleasepool {
//		bentoPlayerOf(h).player.muted = muted != 0;
//	}
//}
//static int bentoPlayerMuted(uintptr_t h) {
//	@autoreleasepool {
//		return bentoPlayerOf(h).player.muted;
//	}
//}
//static int bentoPlayerNext(uintptr_t h, int *w, int *hh) {
//	@autoreleasepool {
//		BentoPlayer *bp = bentoPlayerOf(h);
//		CMTime t = bp.item.currentTime;
//		if (![bp.output hasNewPixelBufferForItemTime:t]) {
//			return 0;
//		}
//		CVPixelBufferRef pb = [bp.output copyPixelBufferForItemTime:t itemTimeForDisplay:NULL];
//		if (pb == NULL) {
//			return 0;
//		}
//		if (bp.pending != NULL) {
//			CVPixelBufferRelease(bp.pending);
//		}
//		bp.pending = pb;
//		int sw = (int)CVPixelBufferGetWidth(pb), sh = (int)CVPixelBufferGetHeight(pb);
//		*w = bp.ta != 0 ? sw : sh;
//		*hh = bp.ta != 0 ? sh : sw;
//		return 1;
//	}
//}
//static void bentoPlayerCopy(uintptr_t h, uint8_t *dst) {
//	BentoPlayer *bp = bentoPlayerOf(h);
//	CVPixelBufferRef pb = bp.pending;
//	if (pb == NULL) {
//		return;
//	}
//	bp.pending = NULL;
//	CVPixelBufferLockBaseAddress(pb, kCVPixelBufferLock_ReadOnly);
//	const uint8_t *src = CVPixelBufferGetBaseAddress(pb);
//	size_t stride = CVPixelBufferGetBytesPerRow(pb);
//	int sw = (int)CVPixelBufferGetWidth(pb), sh = (int)CVPixelBufferGetHeight(pb);
//	int a = bp.ta, b = bp.tb, c = bp.tc, d = bp.td;
//	int dw = a != 0 ? sw : sh;
//	int ox = (a < 0 ? sw - 1 : 0) + (c < 0 ? sh - 1 : 0);
//	int oy = (b < 0 ? sw - 1 : 0) + (d < 0 ? sh - 1 : 0);
//	if (src != NULL) {
//		for (int y = 0; y < sh; y++) {
//			const uint8_t *s = src + (size_t)y * stride;
//			if (a == 1 && d == 1) {
//				uint8_t *o = dst + (size_t)y * dw * 4;
//				for (int x = 0; x < sw; x++, s += 4, o += 4) {
//					o[0] = s[2]; o[1] = s[1]; o[2] = s[0]; o[3] = 255;
//				}
//				continue;
//			}
//			for (int x = 0; x < sw; x++, s += 4) {
//				int dx = a * x + c * y + ox, dy = b * x + d * y + oy;
//				uint8_t *o = dst + ((size_t)dy * dw + dx) * 4;
//				o[0] = s[2]; o[1] = s[1]; o[2] = s[0]; o[3] = 255;
//			}
//		}
//	}
//	CVPixelBufferUnlockBaseAddress(pb, kCVPixelBufferLock_ReadOnly);
//	CVPixelBufferRelease(pb);
//}
//static void bentoRunMainLoop(void) { CFRunLoopRun(); }
//static void bentoPlayerClose(uintptr_t h) {
//	@autoreleasepool {
//		BentoPlayer *bp = (__bridge_transfer BentoPlayer *)(void *)h;
//		[bp.player pause];
//		[[NSNotificationCenter defaultCenter] removeObserver:bp.endObserver];
//		[bp.item removeOutput:bp.output];
//		[bp.player replaceCurrentItemWithPlayerItem:nil];
//		if (bp.pending != NULL) {
//			CVPixelBufferRelease(bp.pending);
//			bp.pending = NULL;
//		}
//	}
//}
import "C"

import (
	"errors"
	"image"
	"time"
	"unsafe"
)

type handle uintptr

func open(path string) (handle, time.Duration, error) {
	cpath := C.CString(path)
	defer C.free(unsafe.Pointer(cpath))
	var seconds C.double
	var cerr *C.char
	h := C.bentoPlayerOpen(cpath, MaxSide, &seconds, &cerr)
	if h == 0 {
		msg := "could not open the video"
		if cerr != nil {
			msg = C.GoString(cerr)
			C.free(unsafe.Pointer(cerr))
		}
		return 0, 0, errors.New(msg)
	}
	return handle(h), seconds2d(seconds), nil
}

func runMainLoop() { C.bentoRunMainLoop() }

func seconds2d(s C.double) time.Duration { return time.Duration(float64(s) * float64(time.Second)) }

func (h handle) c() C.uintptr_t { return C.uintptr_t(h) }

func (h handle) play()                   { C.bentoPlayerPlay(h.c()) }
func (h handle) pause()                  { C.bentoPlayerPause(h.c()) }
func (h handle) playing() bool           { return C.bentoPlayerPlaying(h.c()) != 0 }
func (h handle) seek(at time.Duration)   { C.bentoPlayerSeek(h.c(), C.double(at.Seconds())) }
func (h handle) position() time.Duration { return seconds2d(C.bentoPlayerPosition(h.c())) }
func (h handle) ended() bool             { return C.bentoPlayerEnded(h.c()) != 0 }
func (h handle) muted() bool             { return C.bentoPlayerMuted(h.c()) != 0 }
func (h handle) close()                  { C.bentoPlayerClose(h.c()) }

func (h handle) setMuted(muted bool) {
	m := C.int(0)
	if muted {
		m = 1
	}
	C.bentoPlayerSetMuted(h.c(), m)
}

func (h handle) next() *image.RGBA {
	var w, hh C.int
	if C.bentoPlayerNext(h.c(), &w, &hh) == 0 {
		return nil
	}
	if w <= 0 || hh <= 0 {
		return nil
	}
	img := image.NewRGBA(image.Rect(0, 0, int(w), int(hh)))
	C.bentoPlayerCopy(h.c(), (*C.uint8_t)(unsafe.Pointer(&img.Pix[0])))
	return img
}
