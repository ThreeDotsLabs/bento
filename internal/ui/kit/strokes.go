package kit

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

type Strokes struct {
	Frame   uint64
	Entries map[StrokeKey]*StrokeEntry
}

type StrokeShape uint8

const (
	StrokeRRect StrokeShape = iota
	StrokeEllipse
	StrokeArc
	StrokeChevrons
	FillSector
	StrokePrompt
	StrokeRobot
	FillRobotDots
	StrokeTrend
	StrokeBarricade
	StrokeChip
	StrokeChipPins
	FillChipDie
	StrokeAsleep
)

type StrokeKey struct {
	Shape                  StrokeShape
	Size                   image.Point
	Radius                 int
	Width                  float32
	ArcRadius, From, Sweep float32
	Colour                 color.NRGBA
}

type StrokeEntry struct {
	Ops  op.Ops
	Call op.CallOp
	Used uint64
}

func (s *Strokes) NewFrame() {
	for k, e := range s.Entries {
		if e.Used < s.Frame {
			delete(s.Entries, k)
		}
	}
	s.Frame++
}

func (s *Strokes) Rrect(gtx layout.Context, r image.Rectangle, radius int, width float32, c color.NRGBA) {
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	s.Draw(gtx, StrokeKey{Shape: StrokeRRect, Size: r.Size(), Radius: radius, Width: width, Colour: c}, func(ops *op.Ops, k StrokeKey) clip.PathSpec {
		return clip.UniformRRect(image.Rectangle{Max: k.Size}, k.Radius).Path(ops)
	})
}

func (s *Strokes) Ellipse(gtx layout.Context, size image.Point, width float32, c color.NRGBA) {
	s.Draw(gtx, StrokeKey{Shape: StrokeEllipse, Size: size, Width: width, Colour: c}, func(ops *op.Ops, k StrokeKey) clip.PathSpec {
		return clip.Ellipse{Max: k.Size}.Path(ops)
	})
}

func (s *Strokes) Arc(gtx layout.Context, px int, r, from, sweep, width float32, c color.NRGBA) {
	s.Draw(gtx, StrokeKey{Shape: StrokeArc, Size: image.Pt(px, px), Width: width, ArcRadius: r, From: from, Sweep: sweep, Colour: c}, func(ops *op.Ops, k StrokeKey) clip.PathSpec {
		centre := f32.Pt(float32(k.Size.X)/2, float32(k.Size.Y)/2)
		start := centre.Add(f32.Pt(k.ArcRadius*float32(math.Cos(float64(k.From))), k.ArcRadius*float32(math.Sin(float64(k.From)))))
		var p clip.Path
		p.Begin(ops)
		p.MoveTo(start)
		rel := centre.Sub(start)
		p.Arc(rel, rel, k.Sweep)
		return p.End()
	})
}

func (s *Strokes) Sector(gtx layout.Context, px int, r, from, sweep float32, c color.NRGBA) {
	s.Draw(gtx, StrokeKey{Shape: FillSector, Size: image.Pt(px, px), ArcRadius: r, From: from, Sweep: sweep, Colour: c}, func(ops *op.Ops, k StrokeKey) clip.PathSpec {
		centre := f32.Pt(float32(k.Size.X)/2, float32(k.Size.Y)/2)
		start := centre.Add(f32.Pt(k.ArcRadius*float32(math.Cos(float64(k.From))), k.ArcRadius*float32(math.Sin(float64(k.From)))))
		var p clip.Path
		p.Begin(ops)
		p.MoveTo(centre)
		p.LineTo(start)
		rel := centre.Sub(start)
		p.Arc(rel, rel, k.Sweep)
		p.Close()
		return p.End()
	})
}

func (s *Strokes) Chevrons(gtx layout.Context, px int, width float32, c color.NRGBA) {
	s.Draw(gtx, StrokeKey{Shape: StrokeChevrons, Size: image.Pt(px, px), Width: width, Colour: c}, func(ops *op.Ops, k StrokeKey) clip.PathSpec {
		n := float32(k.Size.X)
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

func (s *Strokes) Glyph(gtx layout.Context, shape StrokeShape, px int, width float32, c color.NRGBA) {
	s.Draw(gtx, StrokeKey{Shape: shape, Size: image.Pt(px, px), Width: width, Colour: c}, func(ops *op.Ops, k StrokeKey) clip.PathSpec {
		u := float32(k.Size.Y) / 12
		pt := func(x, y float32) f32.Point { return f32.Pt(x*u, y*u) }
		var p clip.Path
		p.Begin(ops)
		switch k.Shape {
		case StrokePrompt:
			p.MoveTo(pt(1.6, 2.4))
			p.LineTo(pt(5.2, 5.8))
			p.LineTo(pt(1.6, 9.2))
			p.MoveTo(pt(6.6, 11.2))
			p.LineTo(pt(10.6, 11.2))
		case StrokeRobot:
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
		case StrokeTrend:
			p.MoveTo(pt(0.8, 10.4))
			p.LineTo(pt(4.4, 6.8))
			p.LineTo(pt(6.8, 9.2))
			p.LineTo(pt(11, 5))
			p.MoveTo(pt(7.6, 4.2))
			p.LineTo(pt(11.2, 4.2))
			p.LineTo(pt(11.2, 7.8))
		case StrokeBarricade:
			RoundRectPath(&p, pt, 1.5, 3.5, 10.5, 8, 0.75)
			p.MoveTo(pt(3, 8))
			p.LineTo(pt(3, 10.5))
			p.MoveTo(pt(9, 8))
			p.LineTo(pt(9, 10.5))
			p.MoveTo(pt(2.5, 7.5))
			p.LineTo(pt(5.5, 4))
			p.MoveTo(pt(6, 7.5))
			p.LineTo(pt(9, 4))
		case StrokeChip:
			RoundRectPath(&p, pt, 2.6, 2.6, 9.4, 9.4, 1.2)
		case StrokeChipPins:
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
		case FillChipDie:
			RoundRectPath(&p, pt, 4.7, 4.7, 7.3, 7.3, 0.4)
		case FillRobotDots:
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

func (s *Strokes) Zz(gtx layout.Context, px int, width float32, c color.NRGBA) {
	s.Draw(gtx, StrokeKey{Shape: StrokeAsleep, Size: image.Pt(px, px), Width: width, Colour: c}, func(ops *op.Ops, k StrokeKey) clip.PathSpec {
		u := float32(k.Size.X) / 8
		pt := func(x, y float32) f32.Point { return f32.Pt(x*u, y*u) }
		var p clip.Path
		p.Begin(ops)
		for _, z := range [][3]float32{{7.5, -4, 3}, {10.8, -6.9, 2.4}} {
			x, y, w := z[0], z[1], z[2]
			p.MoveTo(pt(x, y))
			p.LineTo(pt(x+w, y))
			p.LineTo(pt(x, y+w))
			p.LineTo(pt(x+w, y+w))
		}
		return p.End()
	})
}

func (s *Strokes) Draw(gtx layout.Context, k StrokeKey, path func(*op.Ops, StrokeKey) clip.PathSpec) {
	e, ok := s.Entries[k]
	if !ok {
		if s.Entries == nil {
			s.Entries = make(map[StrokeKey]*StrokeEntry)
		}
		e = &StrokeEntry{}
		rec := op.Record(&e.Ops)
		shape := clip.Stroke{Path: path(&e.Ops, k), Width: k.Width}.Op()
		if k.Shape == FillSector || k.Shape == FillRobotDots || k.Shape == FillChipDie {
			shape = clip.Outline{Path: path(&e.Ops, k)}.Op()
		}
		paint.FillShape(&e.Ops, k.Colour, shape)
		e.Call = rec.Stop()
		s.Entries[k] = e
	}
	e.Used = s.Frame
	e.Call.Add(gtx.Ops)
}

func RoundRectPath(p *clip.Path, pt func(x, y float32) f32.Point, x0, y0, x1, y1, r float32) {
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
