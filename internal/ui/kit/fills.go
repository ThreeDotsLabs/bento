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
