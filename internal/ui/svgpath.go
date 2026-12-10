package ui

import (
	"fmt"
	"image"
	"math"
	"strconv"
	"strings"
	"unicode"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"golang.org/x/exp/shiny/iconvg"
	xf32 "golang.org/x/image/math/f32"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
)

type pathSeg struct {
	op  byte
	pts [3]f32.Point
}

func (s pathSeg) points() int {
	switch s.op {
	case 'M', 'L':
		return 1
	case 'C':
		return 3
	}
	return 0
}

func parseSVGPath(d string) ([]pathSeg, error) {
	toks, err := svgTokens(d)
	if err != nil {
		return nil, err
	}
	var segs []pathSeg
	var cur, start, lastCtrl f32.Point
	var lastOp byte
	i := 0
	num := func() (float32, error) {
		if i >= len(toks) || toks[i].cmd != 0 {
			return 0, fmt.Errorf("svg path: number expected at token %d", i)
		}
		i++
		return toks[i-1].num, nil
	}
	nums := func(n int) ([]float32, error) {
		out := make([]float32, n)
		for k := range out {
			v, err := num()
			if err != nil {
				return nil, err
			}
			out[k] = v
		}
		return out, nil
	}
	var cmd byte
	for i < len(toks) {
		if toks[i].cmd != 0 {
			cmd = toks[i].cmd
			i++
		} else if cmd == 0 {
			return nil, fmt.Errorf("svg path: starts with a number")
		}
		rel := unicode.IsLower(rune(cmd))
		up := byte(unicode.ToUpper(rune(cmd)))
		at := func(x, y float32) f32.Point {
			if rel {
				return f32.Pt(cur.X+x, cur.Y+y)
			}
			return f32.Pt(x, y)
		}
		switch up {
		case 'Z':
			segs = append(segs, pathSeg{op: 'Z'})
			cur = start
		case 'M':
			v, err := nums(2)
			if err != nil {
				return nil, err
			}
			cur = at(v[0], v[1])
			start = cur
			segs = append(segs, pathSeg{op: 'M', pts: [3]f32.Point{cur}})
			if rel {
				cmd = 'l'
			} else {
				cmd = 'L'
			}
		case 'L':
			v, err := nums(2)
			if err != nil {
				return nil, err
			}
			cur = at(v[0], v[1])
			segs = append(segs, pathSeg{op: 'L', pts: [3]f32.Point{cur}})
		case 'H':
			v, err := num()
			if err != nil {
				return nil, err
			}
			if rel {
				cur.X += v
			} else {
				cur.X = v
			}
			segs = append(segs, pathSeg{op: 'L', pts: [3]f32.Point{cur}})
		case 'V':
			v, err := num()
			if err != nil {
				return nil, err
			}
			if rel {
				cur.Y += v
			} else {
				cur.Y = v
			}
			segs = append(segs, pathSeg{op: 'L', pts: [3]f32.Point{cur}})
		case 'C', 'S':
			var c1 f32.Point
			var v []float32
			if up == 'C' {
				v, err = nums(6)
				if err != nil {
					return nil, err
				}
				c1 = at(v[0], v[1])
				v = v[2:]
			} else {
				v, err = nums(4)
				if err != nil {
					return nil, err
				}
				c1 = cur
				if lastOp == 'C' || lastOp == 'S' {
					c1 = cur.Mul(2).Sub(lastCtrl)
				}
			}
			c2, end := at(v[0], v[1]), at(v[2], v[3])
			segs = append(segs, pathSeg{op: 'C', pts: [3]f32.Point{c1, c2, end}})
			lastCtrl, cur = c2, end
		case 'Q', 'T':
			var q f32.Point
			var v []float32
			if up == 'Q' {
				v, err = nums(4)
				if err != nil {
					return nil, err
				}
				q = at(v[0], v[1])
				v = v[2:]
			} else {
				v, err = nums(2)
				if err != nil {
					return nil, err
				}
				q = cur
				if lastOp == 'Q' || lastOp == 'T' {
					q = cur.Mul(2).Sub(lastCtrl)
				}
			}
			end := at(v[0], v[1])
			c1 := cur.Add(q.Sub(cur).Mul(2.0 / 3))
			c2 := end.Add(q.Sub(end).Mul(2.0 / 3))
			segs = append(segs, pathSeg{op: 'C', pts: [3]f32.Point{c1, c2, end}})
			lastCtrl, cur = q, end
		case 'A':
			v, err := nums(7)
			if err != nil {
				return nil, err
			}
			end := at(v[5], v[6])
			segs = append(segs, arcSegs(cur, end, v[0], v[1], v[2], v[3] != 0, v[4] != 0)...)
			cur = end
		default:
			return nil, fmt.Errorf("svg path: unknown command %q", cmd)
		}
		lastOp = up
	}
	return segs, nil
}

type svgToken struct {
	cmd byte
	num float32
}

func svgTokens(d string) ([]svgToken, error) {
	var out []svgToken
	i := 0
	var cmd byte
	arg := 0
	for i < len(d) {
		c := d[i]
		switch {
		case c == ' ' || c == ',' || c == '\n' || c == '\t' || c == '\r':
			i++
		case strings.IndexByte("MmLlHhVvCcSsQqTtAaZz", c) >= 0:
			out = append(out, svgToken{cmd: c})
			cmd, arg = c, 0
			i++
		case (cmd == 'A' || cmd == 'a') && (arg%7 == 3 || arg%7 == 4) && (c == '0' || c == '1'):
			out = append(out, svgToken{num: float32(c - '0')})
			arg++
			i++
		default:
			j := i
			if d[j] == '-' || d[j] == '+' {
				j++
			}
			dot := false
			for j < len(d) {
				ch := d[j]
				if ch >= '0' && ch <= '9' {
					j++
				} else if ch == '.' && !dot {
					dot = true
					j++
				} else if (ch == 'e' || ch == 'E') && j+1 < len(d) {
					j++
					if d[j] == '-' || d[j] == '+' {
						j++
					}
				} else {
					break
				}
			}
			if j == i {
				return nil, fmt.Errorf("svg path: unexpected %q", c)
			}
			v, err := strconv.ParseFloat(d[i:j], 32)
			if err != nil {
				return nil, fmt.Errorf("svg path: %w", err)
			}
			out = append(out, svgToken{num: float32(v)})
			arg++
			i = j
		}
	}
	return out, nil
}

func arcSegs(p0, p1 f32.Point, rx, ry, rotDeg float32, large, sweep bool) []pathSeg {
	if p0 == p1 {
		return nil
	}
	if rx == 0 || ry == 0 {
		return []pathSeg{{op: 'L', pts: [3]f32.Point{p1}}}
	}
	fx, fy := math.Abs(float64(rx)), math.Abs(float64(ry))
	phi := float64(rotDeg) * math.Pi / 180
	cos, sin := math.Cos(phi), math.Sin(phi)
	dx, dy := float64(p0.X-p1.X)/2, float64(p0.Y-p1.Y)/2
	x1 := cos*dx + sin*dy
	y1 := -sin*dx + cos*dy
	if l := x1*x1/(fx*fx) + y1*y1/(fy*fy); l > 1 {
		s := math.Sqrt(l)
		fx, fy = fx*s, fy*s
	}
	num := fx*fx*fy*fy - fx*fx*y1*y1 - fy*fy*x1*x1
	den := fx*fx*y1*y1 + fy*fy*x1*x1
	co := math.Sqrt(math.Max(0, num/den))
	if large == sweep {
		co = -co
	}
	cxp, cyp := co*fx*y1/fy, -co*fy*x1/fx
	cx := cos*cxp - sin*cyp + float64(p0.X+p1.X)/2
	cy := sin*cxp + cos*cyp + float64(p0.Y+p1.Y)/2
	angle := func(ux, uy, vx, vy float64) float64 {
		return math.Atan2(ux*vy-uy*vx, ux*vx+uy*vy)
	}
	t1 := angle(1, 0, (x1-cxp)/fx, (y1-cyp)/fy)
	dt := angle((x1-cxp)/fx, (y1-cyp)/fy, (-x1-cxp)/fx, (-y1-cyp)/fy)
	if !sweep && dt > 0 {
		dt -= 2 * math.Pi
	} else if sweep && dt < 0 {
		dt += 2 * math.Pi
	}
	n := int(math.Ceil(math.Abs(dt) / (math.Pi / 2)))
	step := dt / float64(n)
	k := 4.0 / 3 * math.Tan(step/4)
	point := func(t float64) (x, y, tx, ty float64) {
		ex, ey := fx*math.Cos(t), fy*math.Sin(t)
		dxt, dyt := -fx*math.Sin(t), fy*math.Cos(t)
		return cos*ex - sin*ey + cx, sin*ex + cos*ey + cy, cos*dxt - sin*dyt, sin*dxt + cos*dyt
	}
	var segs []pathSeg
	t := t1
	for range n {
		ax, ay, atx, aty := point(t)
		bx, by, btx, bty := point(t + step)
		segs = append(segs, pathSeg{op: 'C', pts: [3]f32.Point{
			f32.Pt(float32(ax+k*atx), float32(ay+k*aty)),
			f32.Pt(float32(bx-k*btx), float32(by-k*bty)),
			f32.Pt(float32(bx), float32(by)),
		}})
		t += step
	}
	segs[len(segs)-1].pts[2] = p1
	return segs
}

type vectorGlyph struct {
	segs []pathSeg
	box  float32
}

func mustVector(d string, box float32) vectorGlyph {
	segs, err := parseSVGPath(d)
	if err != nil {
		panic(err)
	}
	return vectorGlyph{segs: segs, box: box}
}

func (g vectorGlyph) transformed(m f32.Affine2D, box float32) vectorGlyph {
	segs := make([]pathSeg, len(g.segs))
	for i, s := range g.segs {
		segs[i] = s
		for k := range s.points() {
			segs[i].pts[k] = m.Transform(s.pts[k])
		}
	}
	return vectorGlyph{segs: segs, box: box}
}

func (g vectorGlyph) iconVG() []byte {
	var e iconvg.Encoder
	e.Reset(iconvg.Metadata{
		ViewBox: iconvg.Rectangle{Max: xf32.Vec2{g.box, g.box}},
		Palette: iconvg.DefaultPalette,
	})
	started, closed := false, false
	var start f32.Point
	moveTo := func(p f32.Point) {
		if started {
			e.ClosePathAbsMoveTo(p.X, p.Y)
		} else {
			e.StartPath(0, p.X, p.Y)
			started = true
		}
		start, closed = p, false
	}
	for _, s := range g.segs {
		switch s.op {
		case 'M':
			moveTo(s.pts[0])
			continue
		case 'Z':
			closed = true
			continue
		}
		if closed || !started {
			moveTo(start)
		}
		switch s.op {
		case 'L':
			e.AbsLineTo(s.pts[0].X, s.pts[0].Y)
		case 'C':
			e.AbsCubeTo(s.pts[0].X, s.pts[0].Y, s.pts[1].X, s.pts[1].Y, s.pts[2].X, s.pts[2].Y)
		}
	}
	if started {
		e.ClosePathEndPath()
	}
	b, err := e.Bytes()
	if err != nil {
		panic(err)
	}
	return b
}

func (g vectorGlyph) layout(gtx layout.Context, size int, c kit.Colour) layout.Dimensions {
	paint.FillShape(gtx.Ops, c, clip.Outline{Path: g.path(gtx, size, false)}.Op())
	return layout.Dimensions{Size: image.Pt(size, size)}
}

func (g vectorGlyph) stroke(gtx layout.Context, size int, width float32, c kit.Colour) layout.Dimensions {
	paint.FillShape(gtx.Ops, c, clip.Stroke{Path: g.path(gtx, size, true), Width: width}.Op())
	return layout.Dimensions{Size: image.Pt(size, size)}
}

func (g vectorGlyph) path(gtx layout.Context, size int, stroked bool) clip.PathSpec {
	scale := float32(size) / g.box
	var p clip.Path
	p.Begin(gtx.Ops)
	open := false
	for _, s := range g.segs {
		switch s.op {
		case 'M':
			if open && !stroked {
				p.Close()
			}
			p.MoveTo(s.pts[0].Mul(scale))
			open = true
		case 'L':
			p.LineTo(s.pts[0].Mul(scale))
		case 'C':
			p.CubeTo(s.pts[0].Mul(scale), s.pts[1].Mul(scale), s.pts[2].Mul(scale))
		case 'Z':
			p.Close()
			open = false
		}
	}
	return p.End()
}

var pinGlyph = mustVector("M9.5 1.8 14.2 6.5l-1.6.6-2.6 2.6.3 3.1-1.2 1.2L3.9 8.8l1.2-1.2 3.1.3 2.6-2.6zM6.3 9.7 2 14", 16)

var flaskGlyph = mustVector("M5.5 1h5a.5.5 0 0 1 0 1H10v3.9l3.8 6.6A1.7 1.7 0 0 1 12.3 15H3.7a1.7 1.7 0 0 1-1.5-2.5L6 5.9V2h-.5a.5.5 0 0 1 0-1z", 16)

var gitlabMark = mustVector("m23.6004 9.5927-.0337-.0862L20.3.9814a.851.851 0 0 0-.3362-.405.8748.8748 0 0 0-.9997.0539.8748.8748 0 0 0-.29.4399l-2.2055 6.748H7.5375l-2.2057-6.748a.8573.8573 0 0 0-.29-.4412.8748.8748 0 0 0-.9997-.0537.8585.8585 0 0 0-.3362.4049L.4332 9.5015l-.0325.0862a6.0657 6.0657 0 0 0 2.0119 7.0105l.0113.0087.03.0213 4.976 3.7264 2.462 1.8633 1.4995 1.1321a1.0085 1.0085 0 0 0 1.2197 0l1.4995-1.1321 2.4619-1.8633 5.006-3.7489.0125-.01a6.0682 6.0682 0 0 0 2.0094-7.003z", 24)

var githubMark = mustVector("M8 0c4.42 0 8 3.58 8 8a8.013 8.013 0 0 1-5.45 7.59c-.4.08-.55-.17-.55-.38 0-.27.01-1.13.01-2.2 0-.75-.25-1.23-.54-1.48 1.78-.2 3.65-.88 3.65-3.95 0-.88-.31-1.59-.82-2.15.08-.2.36-1.02-.08-2.12 0 0-.67-.22-2.2.82-.64-.18-1.32-.27-2-.27-.68 0-1.36.09-2 .27-1.53-1.03-2.2-.82-2.2-.82-.44 1.1-.16 1.92-.08 2.12-.51.56-.82 1.28-.82 2.15 0 3.06 1.86 3.75 3.64 3.95-.23.2-.44.55-.51 1.07-.46.21-1.61.55-2.33-.66-.15-.24-.6-.83-1.23-.82-.67.01-.27.38.01.53.34.19.73.9.82 1.13.16.45.68 1.31 2.69.94 0 .67.01 1.3.01 1.49 0 .21-.15.45-.55.38A7.995 7.995 0 0 1 0 8c0-4.42 3.58-8 8-8Z", 16)

type subpath struct {
	start  f32.Point
	segs   []pathSeg
	closed bool
}

func subpaths(segs []pathSeg) []subpath {
	var out []subpath
	var cur *subpath
	var start f32.Point
	for _, s := range segs {
		switch s.op {
		case 'M':
			start = s.pts[0]
			out = append(out, subpath{start: start})
			cur = &out[len(out)-1]
		case 'Z':
			if cur != nil {
				cur.closed = true
				cur = nil
			}
		default:
			if cur == nil {
				out = append(out, subpath{start: start})
				cur = &out[len(out)-1]
			}
			cur.segs = append(cur.segs, s)
		}
	}
	return out
}

func cubicAt(p0 f32.Point, c [3]f32.Point, t float32) f32.Point {
	u := 1 - t
	return p0.Mul(u * u * u).Add(c[0].Mul(3 * u * u * t)).Add(c[1].Mul(3 * u * t * t)).Add(c[2].Mul(t * t * t))
}

func (sp subpath) polygon() []f32.Point {
	pts := []f32.Point{sp.start}
	at := sp.start
	for _, s := range sp.segs {
		if s.op == 'C' {
			for _, t := range []float32{0.25, 0.5, 0.75} {
				pts = append(pts, cubicAt(at, s.pts, t))
			}
			at = s.pts[2]
		} else {
			at = s.pts[0]
		}
		pts = append(pts, at)
	}
	return pts
}

func (sp subpath) end() f32.Point {
	if len(sp.segs) == 0 {
		return sp.start
	}
	last := sp.segs[len(sp.segs)-1]
	if last.op == 'C' {
		return last.pts[2]
	}
	return last.pts[0]
}

func (sp subpath) reversed() subpath {
	out := subpath{start: sp.end(), closed: sp.closed}
	for i := len(sp.segs) - 1; i >= 0; i-- {
		from := sp.start
		if i > 0 {
			from = subpath{start: sp.start, segs: sp.segs[:i]}.end()
		}
		s := sp.segs[i]
		if s.op == 'C' {
			out.segs = append(out.segs, pathSeg{op: 'C', pts: [3]f32.Point{s.pts[1], s.pts[0], from}})
		} else {
			out.segs = append(out.segs, pathSeg{op: 'L', pts: [3]f32.Point{from}})
		}
	}
	return out
}

func signedArea(pts []f32.Point) float32 {
	var a float32
	for i, p := range pts {
		q := pts[(i+1)%len(pts)]
		a += p.X*q.Y - q.X*p.Y
	}
	return a / 2
}

func inside(p f32.Point, pts []f32.Point) bool {
	in := false
	for i, a := range pts {
		b := pts[(i+1)%len(pts)]
		if (a.Y > p.Y) != (b.Y > p.Y) && p.X < (b.X-a.X)*(p.Y-a.Y)/(b.Y-a.Y)+a.X {
			in = !in
		}
	}
	return in
}

func evenOdd(segs []pathSeg) []pathSeg {
	subs := subpaths(segs)
	polys := make([][]f32.Point, len(subs))
	for i, sp := range subs {
		polys[i] = sp.polygon()
	}
	var out []pathSeg
	for i, sp := range subs {
		depth := 0
		probe := polys[i][0]
		if len(polys[i]) > 1 {
			probe = polys[i][0].Add(polys[i][1]).Mul(0.5)
		}
		for j := range subs {
			if j != i && inside(probe, polys[j]) {
				depth++
			}
		}
		area := signedArea(polys[i])
		if area != 0 && (area > 0) != (depth%2 == 0) {
			sp = sp.reversed()
		}
		out = append(out, pathSeg{op: 'M', pts: [3]f32.Point{sp.start}})
		out = append(out, sp.segs...)
		if sp.closed {
			out = append(out, pathSeg{op: 'Z'})
		}
	}
	return out
}

func mustMark(d string) vectorGlyph {
	g := mustVector(d, 24)
	g.segs = evenOdd(g.segs)
	return g
}
