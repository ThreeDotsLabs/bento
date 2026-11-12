package ui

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

var fills = struct {
	sync.Mutex
	m map[fillKey]*fillEntry
}{m: map[fillKey]*fillEntry{}}

type fillKey struct {
	ellipse bool
	size    image.Point
	radius  int
	tri     uint8
}

const (
	fillTriNone uint8 = iota
	fillTriRight
	fillTriDown
)

type fillEntry struct {
	ops  op.Ops
	call op.CallOp
}

const fillsMax = 4096

func fillCached(gtx layout.Context, k fillKey, c color.NRGBA) {
	paint.ColorOp{Color: c}.Add(gtx.Ops)
	fillShape(gtx, k)
}

func fillShape(gtx layout.Context, k fillKey) {
	fills.Lock()
	e, ok := fills.m[k]
	if !ok {
		if len(fills.m) >= fillsMax {
			clear(fills.m)
		}
		e = &fillEntry{}
		rec := op.Record(&e.ops)
		var shape clip.Op
		switch {
		case k.tri != fillTriNone:
			shape = triangle(&e.ops, k.size, k.tri)
		case k.ellipse:
			shape = clip.Ellipse{Max: k.size}.Op(&e.ops)
		default:
			shape = clip.UniformRRect(image.Rectangle{Max: k.size}, k.radius).Op(&e.ops)
		}
		area := shape.Push(&e.ops)
		paint.PaintOp{}.Add(&e.ops)
		area.Pop()
		e.call = rec.Stop()
		fills.m[k] = e
	}
	fills.Unlock()
	e.call.Add(gtx.Ops)
}

func triangle(ops *op.Ops, size image.Point, dir uint8) clip.Op {
	w, h := float32(size.X), float32(size.Y)
	var p clip.Path
	p.Begin(ops)
	if dir == fillTriDown {
		p.LineTo(f32.Pt(w, 0))
		p.LineTo(f32.Pt(w/2, h))
	} else {
		p.LineTo(f32.Pt(w, h/2))
		p.LineTo(f32.Pt(0, h))
	}
	p.Close()
	return clip.Outline{Path: p.End()}.Op()
}

func fillTriangle(gtx layout.Context, size image.Point, dir uint8, c color.NRGBA) {
	fillCached(gtx, fillKey{size: size, tri: dir}, c)
}

func fillRoundRect(gtx layout.Context, size image.Point, c color.NRGBA, radius int) {
	if size.X <= 0 || size.Y <= 0 {
		return
	}
	if radius <= 0 {
		paint.FillShape(gtx.Ops, c, clip.Rect{Max: size}.Op())
		return
	}
	fillCached(gtx, fillKey{size: size, radius: radius}, c)
}

func fillRoundRectAt(gtx layout.Context, r image.Rectangle, c color.NRGBA, radius int) {
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	fillRoundRect(gtx, r.Size(), c, radius)
}

func fillEllipse(gtx layout.Context, r image.Rectangle, c color.NRGBA) {
	if r.Dx() <= 0 || r.Dy() <= 0 {
		return
	}
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	fillCached(gtx, fillKey{ellipse: true, size: r.Size()}, c)
}

func fillEllipseLit(gtx layout.Context, r image.Rectangle, top, bottom color.NRGBA) {
	if r.Dx() <= 0 || r.Dy() <= 0 {
		return
	}
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	paint.LinearGradientOp{Stop1: f32.Pt(0, 0), Color1: top, Stop2: f32.Pt(0, float32(r.Dy())), Color2: bottom}.Add(gtx.Ops)
	fillShape(gtx, fillKey{ellipse: true, size: r.Size()})
}
