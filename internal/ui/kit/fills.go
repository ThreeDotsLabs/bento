package kit

import (
	"image"
	"image/color"
	"sync"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

var Fills = struct {
	sync.Mutex
	m map[FillKey]*FillEntry
}{m: map[FillKey]*FillEntry{}}

type FillKey struct {
	Ellipse bool
	Size    image.Point
	Radius  int
	Tri     uint8
	Smooth  bool
}

const (
	FillTriNone uint8 = iota
	FillTriRight
	FillTriDown
	FillTriUp
)

type FillEntry struct {
	Ops  op.Ops
	Call op.CallOp
}

const FillsMax = 4096

func FillCached(gtx layout.Context, k FillKey, c color.NRGBA) {
	paint.ColorOp{Color: c}.Add(gtx.Ops)
	FillShape(gtx, k)
}

func FillShape(gtx layout.Context, k FillKey) {
	Fills.Lock()
	e, ok := Fills.m[k]
	if !ok {
		if len(Fills.m) >= FillsMax {
			clear(Fills.m)
		}
		e = &FillEntry{}
		rec := op.Record(&e.Ops)
		var shape clip.Op
		switch {
		case k.Tri != FillTriNone:
			shape = Triangle(&e.Ops, k.Size, k.Tri)
		case k.Ellipse:
			shape = clip.Ellipse{Max: k.Size}.Op(&e.Ops)
		case k.Smooth:
			shape = SmoothRect(&e.Ops, k.Size, float32(k.Radius))
		default:
			shape = clip.UniformRRect(image.Rectangle{Max: k.Size}, k.Radius).Op(&e.Ops)
		}
		area := shape.Push(&e.Ops)
		paint.PaintOp{}.Add(&e.Ops)
		area.Pop()
		e.Call = rec.Stop()
		Fills.m[k] = e
	}
	Fills.Unlock()
	e.Call.Add(gtx.Ops)
}

func Triangle(ops *op.Ops, size image.Point, dir uint8) clip.Op {
	w, h := float32(size.X), float32(size.Y)
	var p clip.Path
	p.Begin(ops)
	switch dir {
	case FillTriDown:
		p.LineTo(f32.Pt(w, 0))
		p.LineTo(f32.Pt(w/2, h))
	case FillTriUp:
		p.MoveTo(f32.Pt(w/2, 0))
		p.LineTo(f32.Pt(w, h))
		p.LineTo(f32.Pt(0, h))
	default:
		p.LineTo(f32.Pt(w, h/2))
		p.LineTo(f32.Pt(0, h))
	}
	p.Close()
	return clip.Outline{Path: p.End()}.Op()
}

func FillRoundRect(gtx layout.Context, size image.Point, c color.NRGBA, radius int) {
	if size.X <= 0 || size.Y <= 0 {
		return
	}
	if radius <= 0 {
		paint.FillShape(gtx.Ops, c, clip.Rect{Max: size}.Op())
		return
	}
	radius = min(radius, min(size.X, size.Y)/2)
	if radius >= 3 && float32(radius)*2*smoothReach <= float32(min(size.X, size.Y)) {
		FillCached(gtx, FillKey{Size: size, Radius: radius, Smooth: true}, c)
		return
	}
	FillCached(gtx, FillKey{Size: size, Radius: radius}, c)
}

func FillRoundRectAt(gtx layout.Context, r image.Rectangle, c color.NRGBA, radius int) {
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	FillRoundRect(gtx, r.Size(), c, radius)
}

func FillEllipseLit(gtx layout.Context, r image.Rectangle, top, bottom color.NRGBA) {
	if r.Dx() <= 0 || r.Dy() <= 0 {
		return
	}
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	paint.LinearGradientOp{Stop1: f32.Pt(0, 0), Color1: top, Stop2: f32.Pt(0, float32(r.Dy())), Color2: bottom}.Add(gtx.Ops)
	FillShape(gtx, FillKey{Ellipse: true, Size: r.Size()})
}

func FillEllipse(gtx layout.Context, r image.Rectangle, c color.NRGBA) {
	if r.Dx() <= 0 || r.Dy() <= 0 {
		return
	}
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	FillCached(gtx, FillKey{Ellipse: true, Size: r.Size()}, c)
}

const smoothReach = 1.528665

func SmoothRect(ops *op.Ops, size image.Point, r float32) clip.Op {
	return clip.Outline{Path: smoothRectPath(ops, size, r)}.Op()
}

func smoothRectPath(ops *op.Ops, size image.Point, r float32) clip.PathSpec {
	w, h := float32(size.X), float32(size.Y)
	const (
		a = 1.528665
		b = 1.08849296
		c = 0.86840694
		d = 0.63149379
		e = 0.07491139
		f = 0.37282383
		g = 0.16905956
	)
	pt := func(x, y float32) f32.Point { return f32.Pt(x, y) }
	var p clip.Path
	p.Begin(ops)
	p.MoveTo(pt(a*r, 0))
	p.LineTo(pt(w-a*r, 0))
	p.CubeTo(pt(w-b*r, 0), pt(w-c*r, 0), pt(w-d*r, e*r))
	p.CubeTo(pt(w-f*r, g*r), pt(w-g*r, f*r), pt(w-e*r, d*r))
	p.CubeTo(pt(w, c*r), pt(w, b*r), pt(w, a*r))
	p.LineTo(pt(w, h-a*r))
	p.CubeTo(pt(w, h-b*r), pt(w, h-c*r), pt(w-e*r, h-d*r))
	p.CubeTo(pt(w-g*r, h-f*r), pt(w-f*r, h-g*r), pt(w-d*r, h-e*r))
	p.CubeTo(pt(w-c*r, h), pt(w-b*r, h), pt(w-a*r, h))
	p.LineTo(pt(a*r, h))
	p.CubeTo(pt(b*r, h), pt(c*r, h), pt(d*r, h-e*r))
	p.CubeTo(pt(f*r, h-g*r), pt(g*r, h-f*r), pt(e*r, h-d*r))
	p.CubeTo(pt(0, h-c*r), pt(0, h-b*r), pt(0, h-a*r))
	p.LineTo(pt(0, a*r))
	p.CubeTo(pt(0, b*r), pt(0, c*r), pt(e*r, d*r))
	p.CubeTo(pt(g*r, f*r), pt(f*r, g*r), pt(d*r, e*r))
	p.CubeTo(pt(c*r, 0), pt(b*r, 0), pt(a*r, 0))
	p.Close()
	return p.End()
}
