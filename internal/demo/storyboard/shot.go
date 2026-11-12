package storyboard

import (
	"image"
	"math"
	"strings"

	"gioui.org/f32"
)

const emptyBlock = 192

func EmptyShare(img *image.RGBA, r image.Rectangle) float64 {
	r = r.Intersect(img.Bounds())
	total, empty := 0, 0
	for y := r.Min.Y; y+emptyBlock <= r.Max.Y; y += emptyBlock {
		for x := r.Min.X; x+emptyBlock <= r.Max.X; x += emptyBlock {
			total++
			lo, hi := 255, 0
			for yy := y; yy < y+emptyBlock; yy += 2 {
				for xx := x; xx < x+emptyBlock; xx += 2 {
					l := lum(img, xx, yy)
					lo, hi = min(lo, l), max(hi, l)
				}
			}
			if hi-lo < 8 {
				empty++
			}
		}
	}
	if total == 0 {
		return 0
	}
	return float64(empty) / float64(total)
}

const inkStep = 40

func InkNear(img *image.RGBA, p f32.Point, radius float32) bool {
	g := ground(img, p, int(radius)+24)
	c := image.Pt(int(p.X), int(p.Y))
	rr := int(math.Ceil(float64(radius)))
	for y := c.Y - rr; y <= c.Y+rr; y++ {
		for x := c.X - rr; x <= c.X+rr; x++ {
			if (x-c.X)*(x-c.X)+(y-c.Y)*(y-c.Y) > rr*rr || !image.Pt(x, y).In(img.Bounds()) {
				continue
			}
			if abs(lum(img, x, y)-g) > inkStep {
				return true
			}
		}
	}
	return false
}

func InkAlong(img *image.RGBA, a, b f32.Point, w float32) bool {
	d := b.Sub(a)
	n := int(math.Hypot(float64(d.X), float64(d.Y)) / 2)
	runs, in := 0, false
	for i := 0; i <= n; i++ {
		p := a.Add(d.Mul(float32(i) / float32(max(n, 1))))
		hit := InkNear(img, p, w)
		if hit && !in {
			runs++
		}
		in = hit
	}
	return runs >= 3
}

func ground(img *image.RGBA, p f32.Point, r int) int {
	var hist [33]int
	c := image.Pt(int(p.X), int(p.Y))
	box := image.Rect(c.X-r, c.Y-r, c.X+r, c.Y+r).Intersect(img.Bounds())
	for y := box.Min.Y; y < box.Max.Y; y += 2 {
		for x := box.Min.X; x < box.Max.X; x += 2 {
			hist[lum(img, x, y)/8]++
		}
	}
	best := 0
	for i, n := range hist {
		if n > hist[best] {
			best = i
		}
	}
	return best*8 + 4
}

func lum(img *image.RGBA, x, y int) int {
	i := img.PixOffset(x, y)
	p := img.Pix[i : i+3 : i+3]
	return (int(p[0])*299 + int(p[1])*587 + int(p[2])*114) / 1000
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

var panelPrefixes = []string{"toolwindow:", "overview-tile:", "term:"}

func (p *Picture) Cut(frame image.Rectangle) []Anchor {
	var out []Anchor
	for _, a := range p.Anchors {
		panel := false
		for _, pre := range panelPrefixes {
			panel = panel || strings.HasPrefix(a.Label, pre)
		}
		in := a.Bounds.Intersect(frame)
		if !panel || in.Empty() || a.Bounds.Inset(4).In(frame) {
			continue
		}
		if edgeInk(p.Bare, a.Bounds, frame) {
			out = append(out, a)
		}
	}
	return out
}

func edgeInk(img *image.RGBA, r, frame image.Rectangle) bool {
	in := r.Intersect(frame).Inset(6)
	if in.Empty() {
		return false
	}
	const band = 8
	var bands []image.Rectangle
	if r.Min.X < frame.Min.X {
		bands = append(bands, image.Rect(frame.Min.X, in.Min.Y, frame.Min.X+band, in.Max.Y))
	}
	if r.Max.X > frame.Max.X {
		bands = append(bands, image.Rect(frame.Max.X-band, in.Min.Y, frame.Max.X, in.Max.Y))
	}
	if r.Min.Y < frame.Min.Y {
		bands = append(bands, image.Rect(in.Min.X, frame.Min.Y, in.Max.X, frame.Min.Y+band))
	}
	if r.Max.Y > frame.Max.Y {
		bands = append(bands, image.Rect(in.Min.X, frame.Max.Y-band, in.Max.X, frame.Max.Y))
	}
	for _, b := range bands {
		for x := b.Min.X; x < b.Max.X; x += 12 {
			for y := b.Min.Y; y < b.Max.Y; y += 12 {
				c := image.Rect(x, y, min(x+12, b.Max.X), min(y+12, b.Max.Y))
				if flatInk(img, c) {
					return true
				}
			}
		}
	}
	return false
}

func flatInk(img *image.RGBA, c image.Rectangle) bool {
	return !InkBounds(img, c.Inset(-6)).Eq(c.Inset(-6).Intersect(img.Bounds()))
}

func InkBounds(img *image.RGBA, r image.Rectangle) image.Rectangle {
	r = r.Intersect(img.Bounds())
	g := ground(img, f32.Pt(float32(r.Min.X+r.Dx()/2), float32(r.Min.Y+r.Dy()/2)), max(r.Dx(), r.Dy())/2+24)
	ink := func(x, y int) bool { return image.Pt(x, y).In(r) && abs(lum(img, x, y)-g) > inkStep }
	var out image.Rectangle
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if ink(x, y) && glyph(ink, x, y) {
				out = out.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	if out.Empty() {
		return r
	}
	return out
}

func glyph(ink func(x, y int) bool, x, y int) bool {
	n := 1
	for d := 1; d < 6 && ink(x, y-d); d++ {
		n++
	}
	for d := 1; d < 6 && ink(x, y+d); d++ {
		n++
	}
	return n >= 6
}

func GlyphsUnder(img *image.RGBA, r image.Rectangle) int {
	return newGlyphMask(img, r).under(r)
}

func modeLum(img *image.RGBA, r image.Rectangle) int {
	var hist [33]int
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			hist[lum(img, x, y)/8]++
		}
	}
	best := 0
	for i, h := range hist {
		if h > hist[best] {
			best = i
		}
	}
	return best*8 + 4
}
