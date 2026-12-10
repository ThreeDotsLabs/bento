package kit

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"sync"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"golang.org/x/exp/shiny/iconvg"
)

const InterCapHeight = 0.7275

func CapMiddle(gtx layout.Context, sp unit.Sp) int {
	return int(float32(gtx.Sp(sp))*InterCapHeight/2 + 0.5)
}

type InkIcon struct {
	Icon *widget.Icon
	Ink  InkRect
}

type InkRect struct{ MinX, MinY, MaxX, MaxY float32 }

func (r InkRect) dx() float32 { return r.MaxX - r.MinX }
func (r InkRect) dy() float32 { return r.MaxY - r.MinY }

const inkRaster = 96

var inks sync.Map

func NewInkIcon(data []byte) InkIcon {
	ic := MustIcon(data)
	if IconReplacement != nil {
		if r := IconReplacement(ic); r != nil {
			data = r
		}
	}
	if len(data) > 0 {
		if r, ok := inks.Load(&data[0]); ok {
			return InkIcon{Icon: ic, Ink: r.(InkRect)}
		}
	}
	ink := measureInk(data)
	if len(data) > 0 {
		inks.Store(&data[0], ink)
	}
	return InkIcon{Icon: ic, Ink: ink}
}

func measureInk(data []byte) InkRect {
	whole := InkRect{MaxX: 1, MaxY: 1}
	m, err := iconvg.DecodeMetadata(data)
	if err != nil {
		return whole
	}
	img := image.NewAlpha(image.Rect(0, 0, inkRaster, inkRaster))
	var z iconvg.Rasterizer
	z.SetDstImage(img, img.Bounds(), draw.Src)
	if iconvg.Decode(&z, data, &iconvg.DecodeOptions{Palette: &m.Palette}) != nil {
		return whole
	}
	ink := image.Rectangle{Min: image.Pt(inkRaster, inkRaster)}
	for y := range inkRaster {
		for x := range inkRaster {
			if img.AlphaAt(x, y).A > 0x40 {
				ink.Min.X, ink.Min.Y = min(ink.Min.X, x), min(ink.Min.Y, y)
				ink.Max.X, ink.Max.Y = max(ink.Max.X, x+1), max(ink.Max.Y, y+1)
			}
		}
	}
	if ink.Empty() {
		return whole
	}
	s := float32(inkRaster)
	return InkRect{float32(ink.Min.X) / s, float32(ink.Min.Y) / s, float32(ink.Max.X) / s, float32(ink.Max.Y) / s}
}

func (ic InkIcon) Layout(gtx layout.Context, side unit.Dp, c color.NRGBA) layout.Dimensions {
	px := float32(gtx.Dp(side))
	w, h := ic.Ink.dx(), ic.Ink.dy()
	scale := px / max(w, h)
	size := image.Pt(int(math.Round(float64(w*scale))), int(px))
	off := image.Pt(int(math.Round(float64(-ic.Ink.MinX*scale))), int(math.Round(float64((px-h*scale)/2-ic.Ink.MinY*scale))))
	t := op.Offset(off).Push(gtx.Ops)
	cgtx := gtx
	sq := int(math.Round(float64(scale)))
	cgtx.Constraints = layout.Exact(image.Pt(sq, sq))
	DrawIcon(cgtx, ic.Icon, c)
	t.Pop()
	return layout.Dimensions{Size: size}
}
