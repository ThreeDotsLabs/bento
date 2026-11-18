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
	n, total := 0, r.Dx()*r.Dy()
	if pa, sa, ok := pixOf(a); ok {
		if pb, sb, ok := pixOf(b); ok {
			for y := range r.Dy() {
				ra, rb := pa[y*sa:y*sa+4*r.Dx()], pb[y*sb:y*sb+4*r.Dx()]
				for i := 0; i < len(ra); i += 4 {
					if far8(ra[i], rb[i]) || far8(ra[i+1], rb[i+1]) || far8(ra[i+2], rb[i+2]) {
						n++
					}
				}
			}
			return float64(n) / float64(max(total, 1))
		}
	}
	off := b.Bounds().Min.Sub(r.Min)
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

func pixOf(img image.Image) ([]uint8, int, bool) {
	switch v := img.(type) {
	case *image.RGBA:
		return v.Pix[v.PixOffset(v.Rect.Min.X, v.Rect.Min.Y):], v.Stride, true
	case *image.NRGBA:
		if v.Opaque() {
			return v.Pix[v.PixOffset(v.Rect.Min.X, v.Rect.Min.Y):], v.Stride, true
		}
	}
	return nil, 0, false
}

func far8(a, b uint8) bool {
	d := int(a) - int(b)
	return d > 24 || d < -24
}

func far(a, b uint32) bool {
	d := int(a>>8) - int(b>>8)
	return d > 24 || d < -24
}
