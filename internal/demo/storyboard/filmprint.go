package storyboard

import (
	"image"
	"image/color"
	"math"
	"sync"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/ThreeDotsLabs/bento/internal/crash"
)

const (
	filmFrame = time.Second / 24
	printWear = 0.35
	gateSide  = 14
	gateRound = 20
)

var glow = color.NRGBA{R: 255, G: 243, B: 220, A: 255}

func rgb(v uint32) color.NRGBA {
	return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255}
}

func alpha(c color.NRGBA, a float64) color.NRGBA {
	c.A = uint8(math.Round(255 * clamp01(a)))
	return c
}

func shade(a float64) float64 { return 1 - math.Pow(1-clamp01(a), 2.2) }

func lit(bg, a float64) float64 {
	v := bg + clamp01(a)*(1-bg)
	return clamp01((math.Pow(v, 2.2) - math.Pow(bg, 2.2)) / (1 - math.Pow(bg, 2.2)))
}

func lin(v float64) float64 { return math.Pow(clamp01(v), 2.2) }

const filmDark = 20.0 / 255

func lift(a float64) float64 { return lin(filmDark+clamp01(a)*(1-filmDark)) - lin(filmDark) }

func mixed(a, b color.NRGBA, t float64) color.NRGBA {
	mix := func(p, q uint8) uint8 { return uint8(math.Round(float64(p) + (float64(q)-float64(p))*t)) }
	return color.NRGBA{R: mix(a.R, b.R), G: mix(a.G, b.G), B: mix(a.B, b.B), A: 255}
}

type dice uint32

func roll(seed uint32) *dice {
	d := dice(seed*2654435761 + 0x9e3779b9)
	if d == 0 {
		d = 1
	}
	for range 3 {
		d.next()
	}
	return &d
}

func (d *dice) next() float64 {
	x := uint32(*d)
	x ^= x << 13
	x ^= x >> 17
	x ^= x << 5
	*d = dice(x)
	return float64(x>>8) / (1 << 24)
}

var night = filmLook{
	room: rgb(0x3b3831), roomEdge: rgb(0x1b1a17),
	win: rgb(0xf0ebe1), chrome: rgb(0xddd7cb), edge: rgb(0xbcb5a7),
	tab: rgb(0x807a6f), tabFront: rgb(0x0b0a09), front: rgb(0xf0ebe1),
	ink: rgb(0x26231f), dim: rgb(0x807a6f), hi: rgb(0x0b0a09),
	mark: rgb(0x0b0a09), plate: rgb(0x0a0908), plateInk: rgb(0xf4efe5), plateLine: rgb(0x544f47),
	dock: rgb(0x2c2b29), dockEdge: rgb(0x333230),
	sq: rgb(0x5d5952), sqEnd: rgb(0x36332f), sqAlt: rgb(0x504c47), sqAltEnd: rgb(0x2e2c28), sqTop: rgb(0x77736d),
	words: rgb(0x8f897e),
}

func (f *film) gate() image.Rectangle {
	return image.Rect(f.dp(gateSide), f.dp(filmBar), f.px.X-f.dp(gateSide), f.px.Y-f.dp(filmBar))
}

func (f *film) over() image.Rectangle { return f.gate().Inset(-f.dp(16)) }

func (f *film) frame() int { return int(f.clock / filmFrame) }

func (f *film) wear() float64 {
	return min(1.15, printWear*(1+1.4*f.run.head)+0.3*f.run.head)
}

func (f *film) sway() f32.Point {
	if f.still || f.run.head <= 0 {
		return f32.Point{}
	}
	n := f.frame()
	var x, y float64
	g := 1.0
	for k := range 6 {
		d := roll(uint32(n-k)*2 + 77)
		x += g * (d.next() - 0.5)
		y += g * (d.next() - 0.5)
		g *= 0.6
	}
	w := min(f.wear(), 1)
	amp := (1 + 1.6*f.run.head) * min(1, 3*f.run.head)
	return f32.Pt(float32(x*(0.05+0.4*w)*amp), float32(y*(0.12+1.2*w)*amp))
}

func picture(draw func() *image.NRGBA) func() paint.ImageOp {
	p := sync.OnceValue(func() paint.ImageOp { return paint.NewImageOp(draw()) })
	pictures = append(pictures, p)
	return p
}

var pictures []func() paint.ImageOp

func drawPictures() {
	drawPicturesOnce.Do(func() {
		crash.Go("drawing the film's pictures", func() {
			defer close(picturesDrawn)
			for _, p := range pictures {
				p()
			}
			grainTiles()
			for _, m := range mottleTiles {
				m()
			}
		})
	})
}

var (
	drawPicturesOnce sync.Once
	picturesDrawn    = make(chan struct{})
)

func stretchAt(gtx layout.Context, img paint.ImageOp, r image.Rectangle) {
	if r.Empty() {
		return
	}
	sx := float32(r.Dx()) / float32(img.Size().X)
	sy := float32(r.Dy()) / float32(img.Size().Y)
	t := op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(sx, sy)).Offset(f32.Pt(float32(r.Min.X), float32(r.Min.Y)))).Push(gtx.Ops)
	img.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	t.Pop()
}

var roomPicture = picture(func() *image.NRGBA {
	return radial(160, 104, func(x, y float64) color.NRGBA {
		return mixed(night.room, night.roomEdge, min(math.Hypot((x-0.5)/0.62, (y-0.43)/0.58)/0.8, 1))
	})
})

func (f *film) backdrop(gtx layout.Context) {
	stretchAt(gtx, roomPicture(), image.Rectangle{Max: f.px})
}

var glowShadows = [...]struct{ alpha, spread, soft float64 }{{0.2, 2, 17}, {0.13, 30, 60}, {0.06, 110, 150}}

const glowSeen = 0.9

func glowAt(d float64) float64 {
	left := 1.0
	for _, s := range glowShadows {
		left *= 1 - s.alpha*0.5*math.Erfc((d-s.spread)/(s.soft*math.Sqrt2))
	}
	return glowSeen * (1 - left)
}

const (
	glowReach = 460
	winRound  = 10
)

const (
	glowNear = 0.76
	glowFar  = 150
)

func glowGround(d float64) float64 {
	return float64(mixed(night.room, night.roomEdge, min(glowNear+(1-glowNear)*d/glowFar, 1)).G) / 255
}

func glowLight(d float64) color.NRGBA {
	g := glowAt(d)
	if d >= glowReach || g < 0.0005 {
		return color.NRGBA{}
	}
	under, light := glowGround(d), float64(glow.G)/255
	want := lin(under + g*(light-under))
	lo, hi := 0.0, 1.0
	for range 24 {
		a := (lo + hi) / 2
		if lin(under)*(1-a)+lin(light*a) < want {
			lo = a
		} else {
			hi = a
		}
	}
	return alpha(glow, hi)
}

var (
	glowDown = picture(func() *image.NRGBA {
		img := image.NewNRGBA(image.Rect(0, 0, 1, 256))
		for y := range 256 {
			img.SetNRGBA(0, y, glowLight((float64(y)+0.5)/256*glowReach))
		}
		return img
	})
	glowAcross = picture(func() *image.NRGBA {
		img := image.NewNRGBA(image.Rect(0, 0, 256, 1))
		for x := range 256 {
			img.SetNRGBA(x, 0, glowLight((float64(x)+0.5)/256*glowReach))
		}
		return img
	})
	glowCorner = picture(func() *image.NRGBA {
		return radial(160, 160, func(x, y float64) color.NRGBA {
			return glowLight(max(math.Hypot(x, y)*(glowReach+winRound)-winRound, 0))
		})
	})
)

func stretchFrom(gtx layout.Context, img paint.ImageOp, at, by image.Point) {
	if by.X == 0 || by.Y == 0 {
		return
	}
	sx := float32(by.X) / float32(img.Size().X)
	sy := float32(by.Y) / float32(img.Size().Y)
	t := op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(sx, sy)).Offset(f32.Pt(float32(at.X), float32(at.Y)))).Push(gtx.Ops)
	img.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	t.Pop()
}

func (f *film) glowRound(gtx layout.Context, win image.Rectangle) {
	r, by := f.dp(winRound), f.dp(glowReach)
	in := win.Inset(r)
	stretchFrom(gtx, glowDown(), image.Pt(in.Min.X, win.Min.Y), image.Pt(in.Dx(), -by))
	stretchFrom(gtx, glowDown(), image.Pt(in.Min.X, win.Max.Y), image.Pt(in.Dx(), by))
	stretchFrom(gtx, glowAcross(), image.Pt(win.Min.X, in.Min.Y), image.Pt(-by, in.Dy()))
	stretchFrom(gtx, glowAcross(), image.Pt(win.Max.X, in.Min.Y), image.Pt(by, in.Dy()))
	stretchFrom(gtx, glowCorner(), in.Min, image.Pt(-by-r, -by-r))
	stretchFrom(gtx, glowCorner(), image.Pt(in.Max.X, in.Min.Y), image.Pt(by+r, -by-r))
	stretchFrom(gtx, glowCorner(), image.Pt(in.Min.X, in.Max.Y), image.Pt(-by-r, by+r))
	stretchFrom(gtx, glowCorner(), in.Max, image.Pt(by+r, by+r))
}

var poolPicture = picture(func() *image.NRGBA {
	stops := [][2]float64{{0.36, 0}, {0.44, 0.012}, {0.52, 0.045}, {0.60, 0.10}, {0.68, 0.18}, {0.76, 0.28}, {0.84, 0.40}, {0.92, 0.53}, {1, poolEdge}}
	return radial(192, 192, func(x, y float64) color.NRGBA {
		d := math.Hypot(x-0.5, y-0.5) * 2
		a := poolEdge
		for i, s := range stops {
			if d <= s[0] {
				a = s[1]
				if i > 0 {
					p := stops[i-1]
					a = p[1] + (s[1]-p[1])*(d-p[0])/(s[0]-p[0])
				}
				break
			}
		}
		return color.NRGBA{A: uint8(math.Round(255 * shade(a)))}
	})
})

const poolEdge = 0.66

func (f *film) pool(gtx layout.Context) {
	wide := 1.28 - 0.28*clamp01((float64(f.z)-1)/0.6)
	rx, ry := int(0.64*wide*float64(f.px.X)), int(0.84*wide*float64(f.px.Y))
	c := f.light.Round()
	in := image.Rect(c.X-rx, c.Y-ry, c.X+rx, c.Y+ry)
	stretchAt(gtx, poolPicture(), in)
	dark := alpha(color.NRGBA{}, shade(poolEdge))
	all := image.Rectangle{Max: f.px}
	for _, r := range []image.Rectangle{
		{Min: all.Min, Max: image.Pt(all.Max.X, in.Min.Y)},
		{Min: image.Pt(all.Min.X, in.Max.Y), Max: all.Max},
		{Min: image.Pt(all.Min.X, in.Min.Y), Max: image.Pt(in.Min.X, in.Max.Y)},
		{Min: image.Pt(in.Max.X, in.Min.Y), Max: image.Pt(all.Max.X, in.Max.Y)},
	} {
		if r = r.Intersect(all); !r.Empty() {
			paint.FillShape(gtx.Ops, dark, clip.Rect(r).Op())
		}
	}
}

func (f *film) lightAt(hand f32.Point, shown bool) f32.Point {
	at := f.subject
	if shown {
		at = at.Add(hand.Sub(at).Mul(0.34))
	}
	return at
}

const edgeReach = 40

func edgeDark(d float64) color.NRGBA {
	return color.NRGBA{A: uint8(math.Round(255 * shade(0.6*0.5*math.Erfc((d-4)/13/math.Sqrt2))))}
}

var (
	edgeDown = picture(func() *image.NRGBA {
		img := image.NewNRGBA(image.Rect(0, 0, 1, 64))
		for y := range 64 {
			img.SetNRGBA(0, y, edgeDark((float64(y)+0.5)/64*edgeReach))
		}
		return img
	})
	edgeAcross = picture(func() *image.NRGBA {
		img := image.NewNRGBA(image.Rect(0, 0, 64, 1))
		for x := range 64 {
			img.SetNRGBA(x, 0, edgeDark((float64(x)+0.5)/64*edgeReach))
		}
		return img
	})
	edgeCorner = picture(func() *image.NRGBA {
		return radial(96, 96, func(x, y float64) color.NRGBA {
			x, y = x*edgeReach, y*edgeReach
			if x < gateRound && y < gateRound {
				return edgeDark(max(gateRound-math.Hypot(gateRound-x, gateRound-y), 0))
			}
			return edgeDark(min(x, y))
		})
	})
)

func (f *film) gateEdge(gtx layout.Context) {
	gate, by := f.gate(), f.dp(edgeReach)
	in := gate.Inset(by)
	stretchFrom(gtx, edgeDown(), image.Pt(in.Min.X, gate.Min.Y), image.Pt(in.Dx(), by))
	stretchFrom(gtx, edgeDown(), image.Pt(in.Min.X, gate.Max.Y), image.Pt(in.Dx(), -by))
	stretchFrom(gtx, edgeAcross(), image.Pt(gate.Min.X, in.Min.Y), image.Pt(by, in.Dy()))
	stretchFrom(gtx, edgeAcross(), image.Pt(gate.Max.X, in.Min.Y), image.Pt(-by, in.Dy()))
	stretchFrom(gtx, edgeCorner(), gate.Min, image.Pt(by, by))
	stretchFrom(gtx, edgeCorner(), image.Pt(gate.Max.X, gate.Min.Y), image.Pt(-by, by))
	stretchFrom(gtx, edgeCorner(), image.Pt(gate.Min.X, gate.Max.Y), image.Pt(by, -by))
	stretchFrom(gtx, edgeCorner(), gate.Max, image.Pt(-by, -by))
}

const grainSide = 256

const grainFull = 0.42

func grainOf(w float64) float64 { return 0.10 + 0.32*min(w, 1) }

const (
	grainDarkest  = 0.5 * 400 / 255
	grainLightest = 0.5 * 120 / 255
)

type grains struct{ dark, light paint.ImageOp }

var grainTiles = sync.OnceValue(func() grains {
	dark := image.NewNRGBA(image.Rect(0, 0, grainSide, grainSide))
	light := image.NewNRGBA(image.Rect(0, 0, grainSide, grainSide))
	d := roll(2463534242)
	most := lift(grainLightest * grainOf(printWear))
	for i := 0; i < len(dark.Pix); i += 4 {
		n := (d.next()+d.next()+d.next())/3 - 0.5
		if n < 0 {
			dark.Pix[i+3] = uint8(math.Round(255 * shade(min(-n*2*grainDarkest*grainFull, 1))))
			continue
		}
		light.Pix[i], light.Pix[i+1], light.Pix[i+2] = 255, 255, 255
		light.Pix[i+3] = uint8(math.Round(255 * math.Pow(lift(n*2*grainLightest*grainOf(printWear))/most, 1/2.2)))
	}
	t := grains{dark: paint.NewImageOp(dark), light: paint.NewImageOp(light)}
	t.dark.Filter, t.light.Filter = paint.FilterNearest, paint.FilterNearest
	return t
})

func (f *film) grain(gtx layout.Context) {
	if f.still {
		return
	}
	t := grainTiles()
	off, k := grainPlace(f.clock, f.o.Scale, grainSide)
	side := int(float32(grainSide) * k)
	g := grainOf(f.wear())
	for _, tile := range []struct {
		img  paint.ImageOp
		show float64
	}{{t.dark, g / grainFull}, {t.light, lift(grainLightest * g)}} {
		o := paint.PushOpacity(gtx.Ops, float32(tile.show))
		for y := -side; y < f.px.Y; y += side {
			for x := -side; x < f.px.X; x += side {
				at := op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(k, k)).Offset(f32.Pt(float32(x+off.X), float32(y+off.Y)))).Push(gtx.Ops)
				tile.img.Add(gtx.Ops)
				paint.PaintOp{}.Add(gtx.Ops)
				at.Pop()
			}
		}
		o.Pop()
	}
}

const (
	mottleSide = 72
	mottleMost = 0.05 * 0.8 * 0.8
)

var mottleTiles = [3]func() grains{mottleTile(5), mottleTile(17), mottleTile(29)}

func mottleTile(seed uint32) func() grains {
	return sync.OnceValue(func() grains {
		dark := image.NewNRGBA(image.Rect(0, 0, mottleSide, mottleSide))
		light := image.NewNRGBA(image.Rect(0, 0, mottleSide, mottleSide))
		d := roll(seed)
		for i := 0; i < len(dark.Pix); i += 4 {
			n := (d.next()+d.next()+d.next())/3 - 0.5
			if n < 0 {
				dark.Pix[i+3] = uint8(math.Round(255 * min(-n*900/255, 1)))
				continue
			}
			light.Pix[i], light.Pix[i+1], light.Pix[i+2] = 255, 255, 255
			light.Pix[i+3] = uint8(math.Round(255 * math.Pow(lift(min(n*600/255, 1)*mottleMost)/lift(mottleMost), 1/2.2)))
		}
		return grains{dark: paint.NewImageOp(dark), light: paint.NewImageOp(light)}
	})
}

func (f *film) mottle(gtx layout.Context) {
	if f.still || f.run.head <= 0 {
		return
	}
	n := f.frame()
	d := roll(uint32(n)*11 + 5)
	w := min(f.wear(), 0.8)
	most := 0.05 * w * w
	t := mottleTiles[n%len(mottleTiles)]()
	r := image.Rect(-f.dp(float32(d.next()*240)), -f.dp(float32(d.next()*160)), f.px.X, f.px.Y)
	r.Max = r.Min.Add(f.px).Add(image.Pt(f.dp(240), f.dp(160)))
	for _, tile := range []struct {
		img  paint.ImageOp
		show float64
	}{{t.dark, shade(most)}, {t.light, lift(most)}} {
		o := paint.PushOpacity(gtx.Ops, float32(tile.show))
		stretchAt(gtx, tile.img, r)
		o.Pop()
	}
}

func grainPlace(at time.Duration, scale float32, side int) (image.Point, float32) {
	d := roll(uint32(at/filmFrame) + 1)
	x, y := int(d.next()*float64(side)), int(d.next()*float64(side))
	return image.Pt(int(float32(x)*scale), int(float32(y)*scale)), scale
}

var dotPicture = picture(func() *image.NRGBA {
	return radial(32, 32, func(x, y float64) color.NRGBA {
		c := glow
		c.A = uint8(math.Round(255 * clamp01(1-math.Hypot(x-0.5, y-0.5)*2)))
		return c
	})
})

func (f *film) motes(gtx layout.Context) {
	if f.still {
		return
	}
	n := float64(f.frame())
	w, h := float64(f.px.X)/float64(f.o.Scale), float64(f.px.Y)/float64(f.o.Scale)
	for i := range 34 {
		d := roll(uint32(i)*31 + 4242)
		x0, y0, r, a := d.next()*w, filmBar+d.next()*(h-2*filmBar), 0.7+d.next()*1.9, 0.12+d.next()*0.3
		vx, vy, ph := (d.next()-0.5)*0.5, -0.08-d.next()*0.3, d.next()*2*math.Pi
		x := wrapped(x0+n*vx-0.18/0.07*(math.Cos(ph+0.07*n)-math.Cos(ph)), w)
		y := filmBar + wrapped(y0-filmBar+n*vy, h-2*filmBar)
		at := f32.Pt(float32(x), float32(y)).Mul(f.o.Scale)
		seen := clamp01(1.15 - math.Hypot(float64(at.X-f.light.X), float64(at.Y-f.light.Y)*1.25)/float64(640*f.o.Scale))
		if seen <= 0 {
			continue
		}
		side := float32(r*2.4*2) * f.o.Scale
		s := side / float32(dotPicture().Size().X)
		o := paint.PushOpacity(gtx.Ops, float32(lit(0.15, a*seen)))
		t := op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(s, s)).Offset(at.Sub(f32.Pt(side/2, side/2)))).Push(gtx.Ops)
		dotPicture().Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		t.Pop()
		o.Pop()
	}
}

func wrapped(v, m float64) float64 {
	v = math.Mod(v, m)
	if v < 0 {
		v += m
	}
	return v
}

func (f *film) dust(gtx layout.Context) {
	if f.still {
		return
	}
	d := roll(uint32(f.frame())*7 + 3)
	w, head := min(f.wear(), 1), f.run.head
	gate := f.gate()
	at := func() f32.Point {
		return f32.Pt(float32(gate.Min.X)+float32(d.next())*float32(gate.Dx()), float32(gate.Min.Y)+float32(d.next())*float32(gate.Dy()))
	}
	lam := 0.06 + 1.7*w*w + 0.25*w + 4.5*head*head
	n, p, q := 0, math.Exp(-lam), d.next()
	for sum := p; q > sum && n < 14; sum += p {
		n++
		p *= lam / float64(n)
	}
	light := 0.35 + 0.4*head
	for range n {
		c := at()
		r := (0.5 + d.next()*d.next()*(1.6+2.4*w)) * float64(f.o.Scale)
		if d.next() < 0.1*head {
			r *= 3
		}
		rx, ry := float32(r), float32(r*(0.6+d.next()*0.8))
		ink := alpha(color.NRGBA{R: 8, G: 7, B: 6}, shade(0.35+d.next()*0.4))
		if d.next() < light {
			ink = alpha(glow, 0.5*(0.3+d.next()*0.4))
		}
		if r > 2*float64(f.o.Scale) {
			paint.FillShape(gtx.Ops, ink, clip.Outline{Path: blob(gtx.Ops, d, c, rx)}.Op())
			continue
		}
		paint.FillShape(gtx.Ops, ink, clip.Ellipse{Min: c.Sub(f32.Pt(rx, ry)).Round(), Max: c.Add(f32.Pt(rx, ry)).Round().Add(image.Pt(1, 1))}.Op(gtx.Ops))
	}
	if head > 0.2 && d.next() < 0.4*head {
		img, strength := haloPicture(), lit(0.1, 0.08+0.13*d.next())
		if f.k.Grey != nil {
			img, strength = stainPicture(), shade(0.08+0.13*d.next())
		}
		c, r := at(), float32(16+d.next()*48)*f.o.Scale
		edge := clip.Outline{Path: blob(gtx.Ops, d, c, r)}.Op().Push(gtx.Ops)
		o := paint.PushOpacity(gtx.Ops, float32(strength))
		by := f32.Pt(1.3*r, 1.3*r)
		stretchAt(gtx, img, image.Rectangle{Min: c.Sub(by).Round(), Max: c.Add(by).Round()})
		o.Pop()
		edge.Pop()
	}
	if d.next() < 0.012*w+0.03*w*w+0.22*head {
		a := at()
		l, dir := (18+d.next()*46)*float64(f.o.Scale), d.next()*2*math.Pi
		to := a.Add(f32.Pt(float32(math.Cos(dir)*l), float32(math.Sin(dir)*l)))
		bend := a.Add(to.Sub(a).Mul(0.5)).Add(f32.Pt(float32((d.next()-0.5)*20), float32((d.next()-0.5)*20)).Mul(f.o.Scale))
		ink := alpha(color.NRGBA{R: 8, G: 7, B: 6}, shade(0.5))
		if d.next() < head {
			ink = alpha(glow, 0.3)
		}
		var hair clip.Path
		hair.Begin(gtx.Ops)
		hair.MoveTo(a)
		hair.QuadTo(bend, to)
		paint.FillShape(gtx.Ops, ink, clip.Stroke{Path: hair.End(), Width: max(0.9*f.o.Scale, 1)}.Op())
	}
}

var stainPicture = picture(func() *image.NRGBA {
	return radial(96, 96, func(x, y float64) color.NRGBA {
		d := clamp01(1 - math.Hypot(x-0.5, y-0.5)*2)
		return color.NRGBA{R: 8, G: 7, B: 6, A: uint8(math.Round(255 * d * d))}
	})
})

func blob(ops *op.Ops, d *dice, c f32.Point, r float32) clip.PathSpec {
	const n = 10
	var pts [n]f32.Point
	for i := range pts {
		a := float64(i) / n * 2 * math.Pi
		rr := float64(r) * (0.62 + 0.55*d.next())
		pts[i] = c.Add(f32.Pt(float32(math.Cos(a)*rr), float32(math.Sin(a)*rr*0.8)))
	}
	mid := func(a, b f32.Point) f32.Point { return a.Add(b).Mul(0.5) }
	var p clip.Path
	p.Begin(ops)
	p.MoveTo(mid(pts[n-1], pts[0]))
	for i := range pts {
		p.QuadTo(pts[i], mid(pts[i], pts[(i+1)%n]))
	}
	p.Close()
	return p.End()
}

type loopBox struct {
	min, max f32.Point
	free     [4]bool
}

const (
	loopStep    = 3
	loopKnot    = 12
	loopShakeX  = 1.6
	loopShakeY  = 0.7
	loopDriftX  = 1.5
	loopDriftY  = 0.8
	loopTight   = 0.4
	loopOver    = 28
	loopCorner  = 9
	loopRounded = 0.42
)

func loopRadius(w, h float64, s float32) float64 {
	return max(0, min(loopRounded*h, loopCorner*float64(max(s, 1)), w/2))
}

func loop(ops *op.Ops, b loopBox, s float32, seed uint32, drawn float64, buf *loopBuf) clip.PathSpec {
	d := roll(seed*13 + 900)
	k := float64(max(s, 1))
	l, t, r, bt := float64(b.min.X), float64(b.min.Y), float64(b.max.X), float64(b.max.Y)
	rad := loopRadius(r-l, bt-t, s)
	across, down := (r-l)-2*rad, (bt-t)-2*rad
	arc := math.Pi * rad / 2
	whole := 2*across + 2*down + 4*arc
	at := func(dist float64) (p, n [2]float64) {
		dist = math.Mod(dist, whole)
		if dist < 0 {
			dist += whole
		}
		turn := func(cx, cy, from float64) (p, n [2]float64) {
			a := from + dist/arc*math.Pi/2
			n = [2]float64{math.Cos(a), math.Sin(a)}
			return [2]float64{cx + rad*n[0], cy + rad*n[1]}, n
		}
		if dist < across {
			return [2]float64{l + rad + dist, t}, [2]float64{0, -1}
		}
		if dist -= across; dist < arc {
			return turn(r-rad, t+rad, -math.Pi/2)
		}
		if dist -= arc; dist < down {
			return [2]float64{r, t + rad + dist}, [2]float64{1, 0}
		}
		if dist -= down; dist < arc {
			return turn(r-rad, bt-rad, 0)
		}
		if dist -= arc; dist < across {
			return [2]float64{r - rad - dist, bt}, [2]float64{0, 1}
		}
		if dist -= across; dist < arc {
			return turn(l+rad, bt-rad, math.Pi/2)
		}
		if dist -= arc; dist < down {
			return [2]float64{l, bt - rad - dist}, [2]float64{-1, 0}
		}
		dist -= down
		return turn(l+rad, t+rad, math.Pi)
	}
	from := whole - arc/2
	length := whole + min(0.06*whole, loopOver*k)
	steps := max(int(math.Ceil(length/(loopStep*k))), 8)
	knots := grown(buf.knots, int(length/(loopKnot*k))+3)
	buf.knots = knots
	for i := range knots {
		knots[i] = d.next() - 0.5
	}
	room := func(free bool, whole float64) float64 {
		if free {
			return whole
		}
		return 0
	}
	pts := grown(buf.pts, steps+1)
	buf.pts = pts
	for i := range pts {
		u := float64(i) / float64(steps)
		p, n := at(from + u*length)
		side, row := b.free[0], b.free[1]
		if n[0] > 0 {
			side = b.free[2]
		}
		if n[1] > 0 {
			row = b.free[3]
		}
		x, y := n[0]*n[0], n[1]*n[1]
		g := u * length / (loopKnot * k)
		j := int(g)
		shake := knots[j] + (knots[j+1]-knots[j])*eased(g-float64(j))
		out := shake*(x*loopShakeX*(loopTight+(1-loopTight)*room(side, 1))+y*loopShakeY*(loopTight+(1-loopTight)*room(row, 1))) +
			u*(x*room(side, loopDriftX)+y*room(row, loopDriftY))
		pts[i] = f32.Pt(float32(p[0]+n[0]*out*k), float32(p[1]+n[1]*out*k))
	}
	end := clamp01(drawn) * float64(steps)
	n := int(end)
	var path clip.Path
	path.Begin(ops)
	path.MoveTo(pts[0])
	for i := 1; i < n && i < steps; i++ {
		path.QuadTo(pts[i], pts[i].Add(pts[i+1]).Mul(0.5))
	}
	if n >= steps {
		path.LineTo(pts[steps])
	} else if n > 0 {
		last := pts[n-1].Add(pts[n]).Mul(0.5)
		if n == 1 {
			last = pts[0]
		}
		next := pts[n].Add(pts[n+1]).Mul(0.5)
		path.LineTo(last.Add(next.Sub(last).Mul(float32(end - float64(n)))))
	}
	return path.End()
}

type loopBuf struct {
	knots []float64
	pts   []f32.Point
}

func grown[T any](b []T, n int) []T {
	if cap(b) < n {
		return make([]T, n)
	}
	return b[:n]
}
