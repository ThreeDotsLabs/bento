package storyboard

import (
	"image"

	"gioui.org/f32"
)

type Geom struct {
	Stop  Part
	Panel f32.Point
}

func panelFrom(at image.Point, anchor, area image.Rectangle, scale float32) f32.Point {
	from := anchor.Min
	if anchor.Empty() {
		from = area.Min.Add(area.Size().Div(2))
	}
	d := at.Sub(from)
	return f32.Pt(float32(d.X)/scale, float32(d.Y)/scale)
}

func panelAt(dp f32.Point, anchor, area image.Rectangle, scale float32) image.Point {
	from := anchor.Min
	if anchor.Empty() {
		from = area.Min.Add(area.Size().Div(2))
	}
	return from.Add(dp.Mul(scale).Round())
}

type Part [4]float32

func partOf(in, of image.Rectangle) Part {
	w, h := float32(max(of.Dx(), 1)), float32(max(of.Dy(), 1))
	return Part{float32(in.Min.X-of.Min.X) / w, float32(in.Min.Y-of.Min.Y) / h, float32(in.Max.X-of.Min.X) / w, float32(in.Max.Y-of.Min.Y) / h}
}

func (p Part) of(r image.Rectangle) image.Rectangle {
	w, h := float32(r.Dx()), float32(r.Dy())
	return image.Rect(r.Min.X+int(p[0]*w+0.5), r.Min.Y+int(p[1]*h+0.5), r.Min.X+int(p[2]*w+0.5), r.Min.Y+int(p[3]*h+0.5))
}
