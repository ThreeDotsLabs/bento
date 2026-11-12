package storyboard

import (
	"image"

	"gioui.org/gpu/headless"
	"gioui.org/op"
)

type Renderer struct {
	w    *headless.Window
	size image.Point
}

func NewRenderer(size image.Point) (*Renderer, error) {
	w, err := headless.NewWindow(size.X, size.Y)
	if err != nil {
		return nil, err
	}
	return &Renderer{w: w, size: size}, nil
}

func (r *Renderer) Picture(ops *op.Ops) (*image.RGBA, error) {
	if err := r.w.Frame(ops); err != nil {
		return nil, err
	}
	img := image.NewRGBA(image.Rectangle{Max: r.size})
	if err := r.w.Screenshot(img); err != nil {
		return nil, err
	}
	return img, nil
}

func (r *Renderer) Release() { r.w.Release() }

func Differ(a, b image.Image) float64 {
	if a.Bounds().Size() != b.Bounds().Size() {
		return 1
	}
	r := a.Bounds()
	off := b.Bounds().Min.Sub(r.Min)
	n, total := 0, r.Dx()*r.Dy()
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			r1, g1, b1, _ := a.At(x, y).RGBA()
			r2, g2, b2, _ := b.At(x+off.X, y+off.Y).RGBA()
			if far(r1, r2) || far(g1, g2) || far(b1, b2) {
				n++
			}
		}
	}
	return float64(n) / float64(max(total, 1))
}

func far(a, b uint32) bool {
	d := int(a>>8) - int(b>>8)
	return d > 24 || d < -24
}
