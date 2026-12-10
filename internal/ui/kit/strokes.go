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
	Frame    uint64
	Entries  map[StrokeKey]*StrokeEntry
	Rings    int
	RowFills int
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
	FillBarricade
	StrokeChip
	StrokeChipPins
	FillChipDie
	StrokeAsleep
	FillServer
	StrokeBand
	FillRing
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
	s.Rings, s.RowFills = 0, 0
}

func (s *Strokes) Rrect(gtx layout.Context, r image.Rectangle, radius int, width float32, c color.NRGBA) {
	radius = min(radius, min(r.Dx(), r.Dy())/2)
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	s.Draw(gtx, StrokeKey{Shape: StrokeRRect, Size: r.Size(), Radius: radius, Width: width, Colour: c}, func(ops *op.Ops, k StrokeKey) clip.PathSpec {
		return clip.UniformRRect(image.Rectangle{Max: k.Size}, k.Radius).Path(ops)
	})
}

func (s *Strokes) Band(gtx layout.Context, outer image.Rectangle, radius, t int, c color.NRGBA) {
	defer op.Offset(outer.Min).Push(gtx.Ops).Pop()
	s.Draw(gtx, StrokeKey{Shape: StrokeBand, Size: outer.Size(), Radius: radius, Width: float32(t), Colour: c}, bandPath)
}

func bandPath(ops *op.Ops, k StrokeKey) clip.PathSpec {
	h := k.Width / 2
	x0, y0, x1, y1 := h, h, float32(k.Size.X)-h, float32(k.Size.Y)-h
	r := max(min(float32(k.Radius)-h, (x1-x0)/2, (y1-y0)/2), 0)
	const c = 0.5522847
	var p clip.Path
	p.Begin(ops)
	p.MoveTo(f32.Pt(x0+r, y0))
	p.LineTo(f32.Pt(x1-r, y0))
	p.CubeTo(f32.Pt(x1-r+r*c, y0), f32.Pt(x1, y0+r-r*c), f32.Pt(x1, y0+r))
	p.LineTo(f32.Pt(x1, y1-r))
	p.CubeTo(f32.Pt(x1, y1-r+r*c), f32.Pt(x1-r+r*c, y1), f32.Pt(x1-r, y1))
	p.LineTo(f32.Pt(x0+r, y1))
	p.CubeTo(f32.Pt(x0+r-r*c, y1), f32.Pt(x0, y1-r+r*c), f32.Pt(x0, y1-r))
	p.LineTo(f32.Pt(x0, y0+r))
	p.CubeTo(f32.Pt(x0, y0+r-r*c), f32.Pt(x0+r-r*c, y0), f32.Pt(x0+r, y0))
	p.Close()
	return p.End()
}

func (s *Strokes) Ellipse(gtx layout.Context, size image.Point, width float32, c color.NRGBA) {
	s.Draw(gtx, StrokeKey{Shape: StrokeEllipse, Size: size, Width: width, Colour: c}, ellipseInsidePath)
}

func (s *Strokes) FilledRing(gtx layout.Context, side, width int, c color.NRGBA) {
	s.Draw(gtx, StrokeKey{Shape: FillRing, Size: image.Pt(side, side), Width: float32(width), Colour: c}, filledRingPath)
}

func filledRingPath(ops *op.Ops, k StrokeKey) clip.PathSpec {
	c := float32(k.Size.X) / 2
	const q = 0.5522847
	var p clip.Path
	p.Begin(ops)
	circle := func(r float32, dir float32) {
		p.MoveTo(f32.Pt(c, c-r))
		p.CubeTo(f32.Pt(c+dir*r*q, c-r), f32.Pt(c+dir*r, c-r*q), f32.Pt(c+dir*r, c))
		p.CubeTo(f32.Pt(c+dir*r, c+r*q), f32.Pt(c+dir*r*q, c+r), f32.Pt(c, c+r))
		p.CubeTo(f32.Pt(c-dir*r*q, c+r), f32.Pt(c-dir*r, c+r*q), f32.Pt(c-dir*r, c))
		p.CubeTo(f32.Pt(c-dir*r, c-r*q), f32.Pt(c-dir*r*q, c-r), f32.Pt(c, c-r))
		p.Close()
	}
	circle(c, 1)
	if inner := c - k.Width; inner > 0 {
		circle(inner, -1)
	}
	return p.End()
}

func ellipseInsidePath(ops *op.Ops, k StrokeKey) clip.PathSpec {
	return EllipseRingPath(ops, k.Size, k.Width)
}

func EllipseRingPath(ops *op.Ops, size image.Point, width float32) clip.PathSpec {
	h := width / 2
	cx, cy := float32(size.X)/2, float32(size.Y)/2
	rx, ry := max(cx-h, 0), max(cy-h, 0)
	const c = 0.5522847
	var p clip.Path
	p.Begin(ops)
	p.MoveTo(f32.Pt(cx, cy-ry))
	p.CubeTo(f32.Pt(cx+rx*c, cy-ry), f32.Pt(cx+rx, cy-ry*c), f32.Pt(cx+rx, cy))
	p.CubeTo(f32.Pt(cx+rx, cy+ry*c), f32.Pt(cx+rx*c, cy+ry), f32.Pt(cx, cy+ry))
	p.CubeTo(f32.Pt(cx-rx*c, cy+ry), f32.Pt(cx-rx, cy+ry*c), f32.Pt(cx-rx, cy))
	p.CubeTo(f32.Pt(cx-rx, cy-ry*c), f32.Pt(cx-rx*c, cy-ry), f32.Pt(cx, cy-ry))
	p.Close()
	return p.End()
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

func GlyphSize(shape StrokeShape, px int) image.Point {
	switch shape {
	case StrokeTrend:
		return image.Pt((px*16+6)/12, px)
	case FillBarricade:
		return image.Pt((px*11+4)/9, px)
	}
	return image.Pt(px, px)
}

func (s *Strokes) Glyph(gtx layout.Context, shape StrokeShape, px int, width float32, c color.NRGBA) {
	s.Draw(gtx, StrokeKey{Shape: shape, Size: GlyphSize(shape, px), Width: width, Colour: c}, func(ops *op.Ops, k StrokeKey) clip.PathSpec {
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
			p.MoveTo(pt(0.6, 11.4))
			p.LineTo(pt(5, 7))
			p.LineTo(pt(7, 9))
			p.LineTo(pt(15.2, 0.8))
			p.MoveTo(pt(11.2, 0.8))
			p.LineTo(pt(15.2, 0.8))
			p.LineTo(pt(15.2, 4.8))
		case FillBarricade:
			barricadePath(&p, k.Size)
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
		case FillServer:
			for _, y := range []float32{0, 20.0 / 3} {
				RoundRectPath(&p, pt, 0, y, 12, y+16.0/3, 0.7)
				light := pt(8.0/3, y+8.0/3)
				start := light.Add(pt(4.0/3, 0))
				p.MoveTo(start)
				rel := light.Sub(start)
				p.Arc(rel, rel, -2*math.Pi)
				p.Close()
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
		if k.Shape == FillSector || k.Shape == FillRobotDots || k.Shape == FillChipDie || k.Shape == FillServer || k.Shape == FillBarricade || k.Shape == FillRing {
			shape = clip.Outline{Path: path(&e.Ops, k)}.Op()
		}
		paint.FillShape(&e.Ops, k.Colour, shape)
		e.Call = rec.Stop()
		s.Entries[k] = e
	}
	e.Used = s.Frame
	e.Call.Add(gtx.Ops)
}

func barricadePath(p *clip.Path, room image.Point) {
	w, h := room.X, room.Y
	line := max(1, (h+4)/9)
	board := h - max(2, (h*2+4)/9)
	rect := func(x0, y0, x1, y1 int, ccw bool) {
		pts := []f32.Point{f32.Pt(float32(x0), float32(y0)), f32.Pt(float32(x1), float32(y0)), f32.Pt(float32(x1), float32(y1)), f32.Pt(float32(x0), float32(y1))}
		if ccw {
			pts[1], pts[3] = pts[3], pts[1]
		}
		p.MoveTo(pts[0])
		for _, q := range pts[1:] {
			p.LineTo(q)
		}
		p.Close()
	}
	rect(0, 0, w, board, false)
	rect(line, line, w-line, board-line, true)
	for _, x := range []int{2 * line, w - 3*line} {
		rect(x, board, x+line, h, false)
	}
	inW, inTop, inBottom := float32(w-2*line), float32(line), float32(board-line)
	rise := (inBottom - inTop) * 0.6
	thick := float32(line) * 1.4
	for _, third := range []float32{1, 2} {
		mid := float32(line) + inW*third/3
		x := mid - (rise+thick)/2
		p.MoveTo(f32.Pt(x, inBottom))
		p.LineTo(f32.Pt(x+thick, inBottom))
		p.LineTo(f32.Pt(x+thick+rise, inTop))
		p.LineTo(f32.Pt(x+rise, inTop))
		p.Close()
	}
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
