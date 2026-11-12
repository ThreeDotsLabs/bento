package diffimage

import (
	"bytes"
	"image"
	"image/draw"
	"image/gif"
	"time"
)

const animLimit = 256 << 20

type Animation struct {
	g      *gif.GIF
	bounds image.Rectangle
}

func decodeAnimation(b []byte) *Animation {
	g, err := gif.DecodeAll(bytes.NewReader(b))
	if err != nil || len(g.Image) < 2 {
		return nil
	}
	total := 0
	for _, f := range g.Image {
		total += len(f.Pix)
	}
	if total > animLimit {
		return nil
	}
	bounds := image.Rect(0, 0, g.Config.Width, g.Config.Height)
	if bounds.Empty() {
		bounds = g.Image[0].Bounds()
	}
	return &Animation{g: g, bounds: bounds}
}

func (a *Animation) Frames() int { return len(a.g.Image) }

func (a *Animation) Delay(i int) time.Duration {
	d := 0
	if i < len(a.g.Delay) {
		d = a.g.Delay[i]
	}
	if d < 2 {
		d = 10
	}
	return time.Duration(d) * 10 * time.Millisecond
}

type Player struct {
	a      *Animation
	canvas *image.RGBA
	saved  *image.RGBA
	i      int
}

func (a *Animation) Play() *Player {
	p := &Player{a: a, canvas: image.NewRGBA(a.bounds)}
	p.paint()
	return p
}

func (p *Player) Frame() int { return p.i }

func (p *Player) Image() *image.RGBA {
	out := image.NewRGBA(p.canvas.Rect)
	copy(out.Pix, p.canvas.Pix)
	return out
}

func (p *Player) Next() {
	g := p.a.g
	switch p.disposal(p.i) {
	case gif.DisposalBackground:
		draw.Draw(p.canvas, g.Image[p.i].Bounds(), image.Transparent, image.Point{}, draw.Src)
	case gif.DisposalPrevious:
		copy(p.canvas.Pix, p.saved.Pix)
	}
	p.i++
	if p.i >= len(g.Image) {
		p.i = 0
		clear(p.canvas.Pix)
	}
	p.paint()
}

func (p *Player) disposal(i int) byte {
	if i < len(p.a.g.Disposal) {
		return p.a.g.Disposal[i]
	}
	return gif.DisposalNone
}

func (p *Player) paint() {
	if p.disposal(p.i) == gif.DisposalPrevious {
		if p.saved == nil {
			p.saved = image.NewRGBA(p.canvas.Rect)
		}
		copy(p.saved.Pix, p.canvas.Pix)
	}
	f := p.a.g.Image[p.i]
	draw.Draw(p.canvas, f.Bounds(), f, f.Bounds().Min, draw.Over)
}
