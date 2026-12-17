package storyboard

import (
	"fmt"
	"image"
	"math"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/ThreeDotsLabs/bento/internal/demo/scene"
	"github.com/ThreeDotsLabs/bento/internal/ui"
)

type camera struct {
	c      f32.Point
	z      float32
	half   f32.Point
	raster float32
}

func (c Camera) withAlso(anchorOf func(scene.Target) (image.Rectangle, bool)) Camera {
	if len(c.Also) == 0 {
		return c
	}
	ctx := append([]scene.Target{}, c.Context...)
	for _, t := range c.Also {
		if _, ok := anchorOf(t); ok {
			ctx = append(ctx, t)
		}
	}
	c.Context, c.Also = ctx, nil
	return c
}

func placeCamera(c Camera, reads []Read, anchorOf func(scene.Target) (image.Rectangle, bool), size image.Point, scale float32) (cam camera, fit image.Rectangle, err error) {
	w, h := float32(size.X), float32(size.Y)
	cam = camera{c: f32.Pt(w/2, h/2), z: 1, half: f32.Pt(w/2, h/2)}
	switch {
	case c.Back > 0 && c.Back < 1:
		cam.z = c.Back
	case len(c.Context) > 0:
		for _, t := range c.Context {
			a, ok := anchorOf(t)
			if !ok {
				return cam, fit, fmt.Errorf("the camera's context %s is not on screen", t)
			}
			fit = fit.Union(a)
		}
		u := fit.Inset(-int(16 * scale))
		z := clampf(min(readZoom(reads, anchorOf, scale), fitZoom(u, size)), 1, MaxZoom)
		cam = cameraOn(u, z, size)
		if c.Left != (scene.Target{}) {
			if _, ok := anchorOf(c.Left); !ok {
				return cam, fit, fmt.Errorf("the camera's left edge %s is not on screen", c.Left)
			}
			cam = leftEdge(cam, c.Left, anchorOf, size)
		}
	}
	return cam, fit, nil
}

func leftEdge(cam camera, left scene.Target, anchorOf func(scene.Target) (image.Rectangle, bool), size image.Point) camera {
	a, ok := anchorOf(left)
	if !ok || left == (scene.Target{}) {
		return cam
	}
	w := float32(size.X)
	if edge := cam.c.X - w/(2*cam.z); edge < float32(a.Min.X) {
		cam.c.X = min(cam.c.X+float32(a.Min.X)-edge, w-w/(2*cam.z))
	}
	return cam
}

func landCamera(targets []scene.Target, anchorOf func(scene.Target) (image.Rectangle, bool), size image.Point, scale float32) (camera, error) {
	var fit image.Rectangle
	for _, t := range targets {
		a, ok := anchorOf(t)
		if !ok {
			return camera{}, fmt.Errorf("the cut's landing %s is not on screen", t)
		}
		fit = fit.Union(a)
	}
	u := fit.Inset(-int(16 * scale))
	return cameraOn(u, clampf(fitZoom(u, size), 1, MaxZoom), size), nil
}

func fitZoom(u image.Rectangle, size image.Point) float32 {
	return min(float32(size.X)/float32(max(u.Dx(), 1)), float32(size.Y)/float32(max(u.Dy(), 1)))
}

func cameraOn(u image.Rectangle, z float32, size image.Point) camera {
	w, h := float32(size.X), float32(size.Y)
	m := Centre(u)
	return camera{c: f32.Pt(clampf(m.X, w/(2*z), w-w/(2*z)), clampf(m.Y, h/(2*z), h-h/(2*z))), z: z, half: f32.Pt(w/2, h/2)}
}

func readZoom(reads []Read, anchorOf func(scene.Target) (image.Rectangle, bool), scale float32) float32 {
	z := float32(1)
	for _, r := range reads {
		a, ok := anchorOf(r.Target)
		if !ok {
			continue
		}
		h := float32(a.Dy()) * readScale / scale
		if r.Row > 0 {
			h = r.Row * readScale
		}
		if h > 0 {
			z = max(z, float32(r.Px)/h)
		}
	}
	return z
}

const readScale = 2

func (c camera) seen() image.Rectangle {
	z := c.z
	if z <= 0 {
		z = 1
	}
	hx, hy := c.half.X/z, c.half.Y/z
	return image.Rect(int(math.Floor(float64(c.c.X-hx))), int(math.Floor(float64(c.c.Y-hy))), int(math.Ceil(float64(c.c.X+hx))), int(math.Ceil(float64(c.c.Y+hy))))
}

func (c camera) holding(need image.Rectangle, size image.Point) (camera, bool) {
	seen := c.seen()
	if need.In(seen) {
		return c, true
	}
	if need.Dx() > seen.Dx() || need.Dy() > seen.Dy() {
		return c, false
	}
	dx, dy := 0, 0
	if need.Min.X < seen.Min.X {
		dx = need.Min.X - seen.Min.X
	} else if need.Max.X > seen.Max.X {
		dx = need.Max.X - seen.Max.X
	}
	if need.Min.Y < seen.Min.Y {
		dy = need.Min.Y - seen.Min.Y
	} else if need.Max.Y > seen.Max.Y {
		dy = need.Max.Y - seen.Max.Y
	}
	w, h := float32(size.X), float32(size.Y)
	moved := c
	moved.c = f32.Pt(clampf(c.c.X+float32(dx), w/(2*c.z), w-w/(2*c.z)), clampf(c.c.Y+float32(dy), h/(2*c.z), h-h/(2*c.z)))
	return moved, need.In(moved.seen().Inset(-1))
}

func withRoom(cam camera, need image.Rectangle, size image.Point) camera {
	seen := cam.seen()
	w, h := float32(size.X), float32(size.Y)
	shift := func(lo, hi, nlo, nhi int) float32 {
		switch {
		case nhi-nlo > hi-lo:
			return 0
		case nlo < lo:
			return float32(nlo - lo)
		case nhi > hi:
			return float32(nhi - hi)
		}
		return 0
	}
	c := cam
	c.c.X = clampf(cam.c.X+shift(seen.Min.X, seen.Max.X, need.Min.X, need.Max.X), w/(2*cam.z), w-w/(2*cam.z))
	c.c.Y = clampf(cam.c.Y+shift(seen.Min.Y, seen.Max.Y, need.Min.Y, need.Max.Y), h/(2*cam.z), h-h/(2*cam.z))
	return c
}

func (c camera) near(o camera) bool {
	if c.z <= 0 || o.z <= 0 {
		return false
	}
	return math.Abs(float64(o.z/c.z-1)) < sameFraming &&
		math.Abs(float64(o.c.X-c.c.X)) < sameFraming*float64(2*c.half.X) &&
		math.Abs(float64(o.c.Y-c.c.Y)) < sameFraming*float64(2*c.half.Y)
}

const sameFraming = 0.08

func (c camera) at(p f32.Point) f32.Point {
	return p.Sub(c.c).Mul(c.z).Add(c.half)
}

func (c camera) affine() f32.Affine2D {
	return f32.Affine2D{}.Offset(c.c.Mul(-1)).Scale(f32.Point{}, f32.Pt(c.z, c.z)).Offset(c.half)
}

func clampf(x, lo, hi float32) float32 {
	if hi < lo {
		return lo
	}
	return float32(math.Max(float64(lo), math.Min(float64(hi), float64(x))))
}

func place(p float64, area image.Rectangle) (float32, f32.Point) {
	small := 0.42
	s := small + (1-small)*easeZoom(p)
	w, h := float64(area.Dx()), float64(area.Dy())
	x0, y0 := w*0.54, float64(area.Min.Y)+(h-h*small)/2
	x := x0 + (0-x0)*easeZoom(p)
	y := y0 + (float64(area.Min.Y)-y0)*easeZoom(p)
	return float32(s), f32.Pt(float32(x), float32(y))
}

func easeZoom(p float64) float64 {
	if p < 0.35 {
		return 0
	}
	u := (p - 0.35) / 0.65
	return u * u * (3 - 2*u)
}

func smooth(u float64) float64 { return u * u * (3 - 2*u) }

func clamp01(x float64) float64 { return math.Max(0, math.Min(1, x)) }

func drawYours(gtx layout.Context, user *ui.UI, yours op.CallOp, p float64, demoFoot int) {
	size := gtx.Constraints.Max
	small := 0.42
	back := clamp01(p / 0.35)
	s := 1 - (1-small)*smooth(back)
	x := float64(size.X) * 0.04 * smooth(back)
	y := (float64(size.Y) - float64(size.Y)*s) / 2
	alpha := float32(1 - clamp01((p-0.6)/0.4))
	if alpha <= 0 {
		return
	}
	call := yours
	t := op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(float32(s), float32(s))).Offset(f32.Pt(float32(x), float32(y)))).Push(gtx.Ops)
	cl := clip.Rect{Max: size}.Push(gtx.Ops)
	o := paint.PushOpacity(gtx.Ops, alpha)
	call.Add(gtx.Ops)
	o.Pop()
	cl.Pop()
	t.Pop()
	if back > 0.5 {
		at := max(int(y+float64(size.Y)*s), demoFoot) + gtx.Dp(10)
		user.LayoutDemoCaption(gtx, image.Pt(int(x), at), "Your bento · empty for now", alpha)
		user.LayoutDemoCaption(gtx, image.Pt(int(float64(size.X)*0.54), at), "Demo", alpha)
	}
}
