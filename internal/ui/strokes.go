package ui

import (
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

type strokes struct {
	frame   uint64
	entries map[strokeKey]*strokeEntry
}

type strokeShape uint8

const (
	strokeRRect strokeShape = iota
	strokeEllipse
	strokeArc
	strokeChevrons
	fillSector
	strokePrompt
	strokeRobot
	fillRobotDots
	strokeTrend
	strokeBarricade
	strokeChip
	strokeChipPins
	fillChipDie
)

type strokeKey struct {
	shape                  strokeShape
	size                   image.Point
	radius                 int
	width                  float32
	arcRadius, from, sweep float32
	colour                 color.NRGBA
}

type strokeEntry struct {
	ops  op.Ops
	call op.CallOp
	used uint64
}

func (s *strokes) newFrame() {
	for k, e := range s.entries {
		if e.used < s.frame {
			delete(s.entries, k)
		}
	}
	s.frame++
}

func (s *strokes) rrect(gtx layout.Context, r image.Rectangle, radius int, width float32, c color.NRGBA) {
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	s.draw(gtx, strokeKey{shape: strokeRRect, size: r.Size(), radius: radius, width: width, colour: c}, func(ops *op.Ops, k strokeKey) clip.PathSpec {
		return clip.UniformRRect(image.Rectangle{Max: k.size}, k.radius).Path(ops)
	})
}

func (s *strokes) ellipse(gtx layout.Context, size image.Point, width float32, c color.NRGBA) {
	s.draw(gtx, strokeKey{shape: strokeEllipse, size: size, width: width, colour: c}, func(ops *op.Ops, k strokeKey) clip.PathSpec {
		return clip.Ellipse{Max: k.size}.Path(ops)
	})
}

func (s *strokes) arc(gtx layout.Context, px int, r, from, sweep, width float32, c color.NRGBA) {
	s.draw(gtx, strokeKey{shape: strokeArc, size: image.Pt(px, px), width: width, arcRadius: r, from: from, sweep: sweep, colour: c}, func(ops *op.Ops, k strokeKey) clip.PathSpec {
		centre := f32.Pt(float32(k.size.X)/2, float32(k.size.Y)/2)
		start := centre.Add(f32.Pt(k.arcRadius*float32(math.Cos(float64(k.from))), k.arcRadius*float32(math.Sin(float64(k.from)))))
		var p clip.Path
		p.Begin(ops)
		p.MoveTo(start)
		rel := centre.Sub(start)
		p.Arc(rel, rel, k.sweep)
		return p.End()
	})
}

func (s *strokes) sector(gtx layout.Context, px int, r, from, sweep float32, c color.NRGBA) {
	s.draw(gtx, strokeKey{shape: fillSector, size: image.Pt(px, px), arcRadius: r, from: from, sweep: sweep, colour: c}, func(ops *op.Ops, k strokeKey) clip.PathSpec {
		centre := f32.Pt(float32(k.size.X)/2, float32(k.size.Y)/2)
		start := centre.Add(f32.Pt(k.arcRadius*float32(math.Cos(float64(k.from))), k.arcRadius*float32(math.Sin(float64(k.from)))))
		var p clip.Path
		p.Begin(ops)
		p.MoveTo(centre)
		p.LineTo(start)
		rel := centre.Sub(start)
		p.Arc(rel, rel, k.sweep)
		p.Close()
		return p.End()
	})
}

func (s *strokes) chevrons(gtx layout.Context, px int, width float32, c color.NRGBA) {
	s.draw(gtx, strokeKey{shape: strokeChevrons, size: image.Pt(px, px), width: width, colour: c}, func(ops *op.Ops, k strokeKey) clip.PathSpec {
		n := float32(k.size.X)
		var p clip.Path
		p.Begin(ops)
		for _, x := range []float32{0.2, 0.5} {
			p.MoveTo(f32.Pt(n*x, n*0.25))
			p.LineTo(f32.Pt(n*(x+0.25), n*0.5))
			p.LineTo(f32.Pt(n*x, n*0.75))
		}
		return p.End()
	})
}

func (s *strokes) glyph(gtx layout.Context, shape strokeShape, px int, width float32, c color.NRGBA) {
	s.draw(gtx, strokeKey{shape: shape, size: image.Pt(px, px), width: width, colour: c}, func(ops *op.Ops, k strokeKey) clip.PathSpec {
		u := float32(k.size.Y) / 12
		pt := func(x, y float32) f32.Point { return f32.Pt(x*u, y*u) }
		var p clip.Path
		p.Begin(ops)
		switch k.shape {
		case strokePrompt:
			p.MoveTo(pt(1.6, 2.4))
			p.LineTo(pt(5.2, 5.8))
			p.LineTo(pt(1.6, 9.2))
			p.MoveTo(pt(6.6, 11.2))
			p.LineTo(pt(10.6, 11.2))
		case strokeRobot:
			x0, y0, x1, y1, r := float32(1.2), float32(4.4), float32(10.8), float32(11.2), float32(2)
			p.MoveTo(pt(x0+r, y0))
			p.LineTo(pt(x1-r, y0))
			p.QuadTo(pt(x1, y0), pt(x1, y0+r))
			p.LineTo(pt(x1, y1-r))
			p.QuadTo(pt(x1, y1), pt(x1-r, y1))
			p.LineTo(pt(x0+r, y1))
			p.QuadTo(pt(x0, y1), pt(x0, y1-r))
			p.LineTo(pt(x0, y0+r))
			p.QuadTo(pt(x0, y0), pt(x0+r, y0))
			p.Close()
			p.MoveTo(pt(6, 4.4))
			p.LineTo(pt(6, 2.2))
		case strokeTrend:
			p.MoveTo(pt(0.8, 10.4))
			p.LineTo(pt(4.4, 6.8))
			p.LineTo(pt(6.8, 9.2))
			p.LineTo(pt(11, 5))
			p.MoveTo(pt(7.6, 4.2))
			p.LineTo(pt(11.2, 4.2))
			p.LineTo(pt(11.2, 7.8))
		case strokeBarricade:
			roundRectPath(&p, pt, 1.5, 3.5, 10.5, 8, 0.75)
			p.MoveTo(pt(3, 8))
			p.LineTo(pt(3, 10.5))
			p.MoveTo(pt(9, 8))
			p.LineTo(pt(9, 10.5))
			p.MoveTo(pt(2.5, 7.5))
			p.LineTo(pt(5.5, 4))
			p.MoveTo(pt(6, 7.5))
			p.LineTo(pt(9, 4))
		case strokeChip:
			roundRectPath(&p, pt, 2.6, 2.6, 9.4, 9.4, 1.2)
		case strokeChipPins:
			for _, at := range []float32{4.8, 7.2} {
				p.MoveTo(pt(at, 0.8))
				p.LineTo(pt(at, 2.6))
				p.MoveTo(pt(at, 9.4))
				p.LineTo(pt(at, 11.2))
				p.MoveTo(pt(0.8, at))
				p.LineTo(pt(2.6, at))
				p.MoveTo(pt(9.4, at))
				p.LineTo(pt(11.2, at))
			}
		case fillChipDie:
			roundRectPath(&p, pt, 4.7, 4.7, 7.3, 7.3, 0.4)
		case fillRobotDots:
			for _, d := range [][3]float32{{6, 1, 0.95}, {4.1, 7.8, 1}, {7.9, 7.8, 1}} {
				start := pt(d[0]+d[2], d[1])
				p.MoveTo(start)
				rel := pt(d[0], d[1]).Sub(start)
				p.Arc(rel, rel, 2*math.Pi)
				p.Close()
			}
		}
		return p.End()
	})
}

func (s *strokes) draw(gtx layout.Context, k strokeKey, path func(*op.Ops, strokeKey) clip.PathSpec) {
	e, ok := s.entries[k]
	if !ok {
		if s.entries == nil {
			s.entries = make(map[strokeKey]*strokeEntry)
		}
		e = &strokeEntry{}
		rec := op.Record(&e.ops)
		shape := clip.Stroke{Path: path(&e.ops, k), Width: k.width}.Op()
		if k.shape == fillSector || k.shape == fillRobotDots || k.shape == fillChipDie {
			shape = clip.Outline{Path: path(&e.ops, k)}.Op()
		}
		paint.FillShape(&e.ops, k.colour, shape)
		e.call = rec.Stop()
		s.entries[k] = e
	}
	e.used = s.frame
	e.call.Add(gtx.Ops)
}

func roundRectPath(p *clip.Path, pt func(x, y float32) f32.Point, x0, y0, x1, y1, r float32) {
	p.MoveTo(pt(x0+r, y0))
	p.LineTo(pt(x1-r, y0))
	p.QuadTo(pt(x1, y0), pt(x1, y0+r))
	p.LineTo(pt(x1, y1-r))
	p.QuadTo(pt(x1, y1), pt(x1-r, y1))
	p.LineTo(pt(x0+r, y1))
	p.QuadTo(pt(x0, y1), pt(x0, y1-r))
	p.LineTo(pt(x0, y0+r))
	p.QuadTo(pt(x0, y0), pt(x0+r, y0))
	p.Close()
}
