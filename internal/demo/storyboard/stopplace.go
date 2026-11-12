package storyboard

import (
	"image"
	"math"

	"gioui.org/f32"
)

type glyphMask struct {
	r   image.Rectangle
	sum []int32
	w   int
}

func newGlyphMask(img *image.RGBA, r image.Rectangle) *glyphMask {
	r = r.Intersect(img.Bounds())
	w, h := r.Dx(), r.Dy()
	m := &glyphMask{r: r, w: w + 1, sum: make([]int32, (w+1)*(h+1))}
	const cell = 24
	on := make([]bool, w*h)
	for cy := r.Min.Y; cy < r.Max.Y; cy += cell {
		for cx := r.Min.X; cx < r.Max.X; cx += cell {
			c := image.Rect(cx, cy, min(cx+cell, r.Max.X), min(cy+cell, r.Max.Y))
			g := modeLum(img, c)
			ink := func(x, y int) bool {
				return image.Pt(x, y).In(r) && abs(lum(img, x, y)-g) > inkStep
			}
			for y := c.Min.Y; y < c.Max.Y; y++ {
				for x := c.Min.X; x < c.Max.X; x++ {
					if !ink(x, y) {
						continue
					}
					run := 1
					for d := 1; d <= 60 && ink(x, y-d); d++ {
						run++
					}
					for d := 1; d <= 60 && ink(x, y+d); d++ {
						run++
					}
					on[(y-r.Min.Y)*w+(x-r.Min.X)] = run >= 6 && run <= 60
				}
			}
		}
	}
	for y := range h {
		row := int32(0)
		for x := range w {
			if on[y*w+x] {
				row++
			}
			m.sum[(y+1)*m.w+x+1] = m.sum[y*m.w+x+1] + row
		}
	}
	return m
}

func (m *glyphMask) under(q image.Rectangle) int {
	q = q.Intersect(m.r).Sub(m.r.Min)
	if q.Empty() {
		return 0
	}
	at := func(x, y int) int32 { return m.sum[y*m.w+x] }
	return int(at(q.Max.X, q.Max.Y) - at(q.Min.X, q.Max.Y) - at(q.Max.X, q.Min.Y) + at(q.Min.X, q.Min.Y))
}

func (m *glyphMask) along(a, b f32.Point) bool {
	d := b.Sub(a)
	l := float32(math.Hypot(float64(d.X), float64(d.Y)))
	if l < 40 {
		return false
	}
	u := d.Mul(1 / l)
	for t := float32(28); t < l-10; t += 3 {
		p := a.Add(u.Mul(t)).Round()
		if m.under(image.Rect(p.X-20, p.Y-20, p.X+21, p.Y+21)) > 0 {
			return true
		}
	}
	return false
}

func clearPlace(m *glyphMask, size image.Point, anchor, from image.Rectangle, avoid []image.Rectangle, frame image.Rectangle, limit, step, room int) (image.Point, bool) {
	best, bestD := image.Point{}, math.MaxFloat64
	for y := frame.Min.Y; y+size.Y <= frame.Max.Y; y += step {
		for x := frame.Min.X; x+size.X <= frame.Max.X; x += step {
			r := image.Rect(x, y, x+size.X, y+size.Y)
			if m.under(r.Inset(-room)) > GlyphNoise {
				continue
			}
			hit := !anchor.Empty() && r.Overlaps(anchor)
			for _, a := range avoid {
				hit = hit || r.Overlaps(a)
			}
			if hit {
				continue
			}
			var d float64
			if anchor.Empty() {
				c := Centre(r).Sub(Centre(from))
				d = math.Hypot(float64(c.X), float64(c.Y))
			} else {
				pc := Centre(r)
				d0 := f32.Pt(clampf(pc.X, float32(anchor.Min.X+6), float32(anchor.Max.X-6)), clampf(pc.Y, float32(anchor.Min.Y+4), float32(anchor.Max.Y-4)))
				d1 := f32.Pt(clampf(d0.X, float32(r.Min.X), float32(r.Max.X)), clampf(d0.Y, float32(r.Min.Y), float32(r.Max.Y)))
				l := d1.Sub(d0)
				d = math.Hypot(float64(l.X), float64(l.Y))
				if d > float64(limit) || m.along(d0, d1) {
					continue
				}
				q := d0.Round()
				if m.under(image.Rect(q.X-9, q.Y-9, q.X+10, q.Y+10)) > 0 || m.under(image.Rect(q.X-30, q.Y-30, q.X+31, q.Y+31)) == 0 {
					continue
				}
			}
			if d < bestD {
				best, bestD = r.Min, d
			}
		}
	}
	return best, bestD < math.MaxFloat64
}

const GlyphNoise = 60
