// SPDX-License-Identifier: Unlicense OR MIT

//go:build !nometal

package app

import (
	"errors"

	"gioui.org/gpu"
)

/*
#cgo CFLAGS: -Werror -xobjective-c -fobjc-arc
#cgo LDFLAGS: -framework QuartzCore -framework Metal

#import <Metal/Metal.h>
#import <QuartzCore/CAMetalLayer.h>

#include <CoreFoundation/CoreFoundation.h>

static CFTypeRef createMetalDevice(void) {
	@autoreleasepool {
		id<MTLDevice> dev = MTLCreateSystemDefaultDevice();
		return CFBridgingRetain(dev);
	}
}

static void setupLayer(CFTypeRef layerRef, CFTypeRef devRef) {
	@autoreleasepool {
		CAMetalLayer *layer = (__bridge CAMetalLayer *)layerRef;
		id<MTLDevice> dev = (__bridge id<MTLDevice>)devRef;
		layer.device = dev;
		// Package gpu assumes an sRGB-encoded framebuffer.
		layer.pixelFormat = MTLPixelFormatBGRA8Unorm_sRGB;
		if (@available(iOS 11.0, *)) {
			// Never let nextDrawable time out and return nil.
			layer.allowsNextDrawableTimeout = NO;
		}
	}
}

static CFTypeRef nextDrawable(CFTypeRef layerRef) {
	@autoreleasepool {
		CAMetalLayer *layer = (__bridge CAMetalLayer *)layerRef;
		return CFBridgingRetain([layer nextDrawable]);
	}
}

static CFTypeRef drawableTexture(CFTypeRef drawableRef) {
	@autoreleasepool {
		id<CAMetalDrawable> drawable = (__bridge id<CAMetalDrawable>)drawableRef;
		return CFBridgingRetain(drawable.texture);
	}
}

// bento: when each drawable was shown (presentedTime, host seconds;
// 0 for one never shown), the last gio_shownCap of them, for a trace.
#include <stdatomic.h>
#define gio_shownCap 1024
static double gio_shown[gio_shownCap];
static _Atomic unsigned long gio_shownN;

static unsigned long gio_shownCount(void) { return atomic_load(&gio_shownN); }
static double gio_shownAt(unsigned long i) { return gio_shown[i % gio_shownCap]; }

static void setPresentsWithTransaction(CFTypeRef layerRef, int on) {
	@autoreleasepool {
		CAMetalLayer *layer = (__bridge CAMetalLayer *)layerRef;
		layer.presentsWithTransaction = on ? YES : NO;
	}
}

static void presentDrawable(CFTypeRef queueRef, CFTypeRef drawableRef, double at) {
	@autoreleasepool {
		id<MTLDrawable> drawable = (__bridge id<MTLDrawable>)drawableRef;
		id<MTLCommandQueue> queue = (__bridge id<MTLCommandQueue>)queueRef;
		id<MTLCommandBuffer> cmdBuffer = [queue commandBuffer];
		[cmdBuffer commit];
		[cmdBuffer waitUntilScheduled];
		[drawable addPresentedHandler:^(id<MTLDrawable> d) {
			unsigned long i = atomic_load(&gio_shownN);
			gio_shown[i % gio_shownCap] = d.presentedTime;
			atomic_store(&gio_shownN, i + 1);
		}];
		if (at > 0) {
			[drawable presentAtTime:at];
		} else {
			[drawable present];
		}
	}
}

static CFTypeRef newCommandQueue(CFTypeRef devRef) {
	@autoreleasepool {
		id<MTLDevice> dev = (__bridge id<MTLDevice>)devRef;
		return CFBridgingRetain([dev newCommandQueue]);
	}
}
*/
import "C"

type mtlContext struct {
	dev      C.CFTypeRef
	view     C.CFTypeRef
	layer    C.CFTypeRef
	queue    C.CFTypeRef
	drawable C.CFTypeRef
	texture  C.CFTypeRef
	// timed is whether drawables are shown at a time (presentAt), out
	// of Core Animation's transactions.
	timed bool
}

func newMtlContext(w *window) (*mtlContext, error) {
	dev := C.createMetalDevice()
	if dev == 0 {
		return nil, errors.New("metal: MTLCreateSystemDefaultDevice failed")
	}
	view := w.contextView()
	layer := getMetalLayer(view)
	if layer == 0 {
		C.CFRelease(dev)
		return nil, errors.New("metal: CAMetalLayer construction failed")
	}
	queue := C.newCommandQueue(dev)
	if queue == 0 {
		C.CFRelease(dev)
		C.CFRelease(layer)
		return nil, errors.New("metal: [MTLDevice newCommandQueue] failed")
	}
	C.setupLayer(layer, dev)
	c := &mtlContext{
		dev:   dev,
		view:  view,
		layer: layer,
		queue: queue,
	}
	return c, nil
}

func (c *mtlContext) RenderTarget() (gpu.RenderTarget, error) {
	if c.drawable != 0 || c.texture != 0 {
		return nil, errors.New("metal:a previous RenderTarget wasn't Presented")
	}
	c.drawable = C.nextDrawable(c.layer)
	if c.drawable == 0 {
		return nil, errors.New("metal: [CAMetalLayer nextDrawable] failed")
	}
	c.texture = C.drawableTexture(c.drawable)
	if c.texture == 0 {
		return nil, errors.New("metal: CADrawable.texture is nil")
	}
	return gpu.MetalRenderTarget{
		Texture: uintptr(c.texture),
	}, nil
}

func (c *mtlContext) API() gpu.API {
	return gpu.Metal{
		Device:      uintptr(c.dev),
		Queue:       uintptr(c.queue),
		PixelFormat: int(C.MTLPixelFormatBGRA8Unorm_sRGB),
	}
}

func (c *mtlContext) Release() {
	C.CFRelease(c.queue)
	C.CFRelease(c.dev)
	C.CFRelease(c.layer)
	if c.drawable != 0 {
		C.CFRelease(c.drawable)
	}
	if c.texture != 0 {
		C.CFRelease(c.texture)
	}
	*c = mtlContext{}
}

func (c *mtlContext) Present() error {
	C.CFRelease(c.texture)
	c.texture = 0
	at := presentAt
	presentAt = 0
	if on := at > 0; on != c.timed {
		// Presented with Core Animation's transaction, a drawable is
		// shown when it commits, whatever time it asked for.
		c.timed = on
		C.setPresentsWithTransaction(c.layer, boolInt(!on))
	}
	C.presentDrawable(c.queue, c.drawable, C.double(at))
	C.CFRelease(c.drawable)
	c.drawable = 0
	return nil
}

func (c *mtlContext) Lock() error {
	return nil
}

func (c *mtlContext) Unlock() {}

func (c *mtlContext) Refresh() error {
	resizeDrawable(c.view, c.layer)
	return nil
}

func (w *window) NewContext() (context, error) {
	return newMtlContext(w)
}

// Shown are the times the window's frames were shown on the display
// since the n-th (bento, a trace's): host seconds, as
// CACurrentMediaTime, 0 for a frame never shown; and the count to ask
// from next. Frames past the last 1024 are lost.
func Shown(n uint64) ([]float64, uint64) {
	end := uint64(C.gio_shownCount())
	if end-n > 1024 {
		n = end - 1024
	}
	var ts []float64
	for i := n; i < end; i++ {
		ts = append(ts, float64(C.gio_shownAt(C.ulong(i))))
	}
	return ts, end
}

// ShownLately is when the window's last n frames were shown on the
// display, oldest first, each in seconds before now, -1 for a frame never
// shown (bento, a freeze report's). A frame still on its way is not in it.
func ShownLately(n int) []float64 {
	end := uint64(C.gio_shownCount())
	start := uint64(0)
	if end > uint64(n) {
		start = end - uint64(n)
	}
	now := float64(C.CACurrentMediaTime())
	out := make([]float64, 0, end-start)
	for i := start; i < end; i++ {
		at := float64(C.gio_shownAt(C.ulong(i)))
		if at == 0 {
			out = append(out, -1)
			continue
		}
		out = append(out, now-at)
	}
	return out
}

// presentAt is when the frame being drawn is to be shown, in host
// seconds, 0 for as soon as it is drawn (bento, SetPaced); set and read
// on the main thread.
var presentAt float64

func boolInt(b bool) C.int {
	if b {
		return 1
	}
	return 0
}
