// SPDX-License-Identifier: Unlicense OR MIT

package widget

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	"gioui.org/internal/f32color"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"golang.org/x/exp/shiny/iconvg"
)

type Icon struct {
	src []byte
	// Cached values.
	op       paint.ImageOp
	imgSize  int
	imgColor color.NRGBA
}

const defaultIconSize = unit.Dp(24)

// NewIcon returns a new Icon from IconVG data.
func NewIcon(data []byte) (*Icon, error) {
	_, err := iconvg.DecodeMetadata(data)
	if err != nil {
		return nil, err
	}
	return &Icon{src: data}, nil
}

// Layout displays the icon with its size set to the X minimum constraint.
func (ic *Icon) Layout(gtx layout.Context, color color.NRGBA) layout.Dimensions {
	sz := gtx.Constraints.Min.X
	if sz == 0 {
		sz = gtx.Dp(defaultIconSize)
	}
	size := gtx.Constraints.Constrain(image.Pt(sz, sz))
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()

	ico := ic.image(size.X, color)
	ico.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	return layout.Dimensions{
		Size: ico.Size(),
	}
}

func (ic *Icon) image(sz int, color color.NRGBA) paint.ImageOp {
	if sz == ic.imgSize && color == ic.imgColor {
		return ic.op
	}
	m, _ := iconvg.DecodeMetadata(ic.src)
	dx, dy := m.ViewBox.AspectRatio()
	img := image.NewRGBA(image.Rectangle{Max: image.Point{X: sz, Y: int(float32(sz) * dy / dx)}})
	var ico iconvg.Rasterizer
	ico.SetDstImage(img, img.Bounds(), draw.Src)
	// bento: the glyph is rasterised as its coverage (opaque white), and
	// the colour put in by linearCoverage, so an edge blends as a path's
	// does (BENTO.md, Icons blended in linear light).
	m.Palette[0] = f32color.NRGBAToLinearRGBA(coverageInk)
	iconvg.Decode(&ico, ic.src, &iconvg.DecodeOptions{
		Palette: &m.Palette,
	})
	linearCoverage(img, color)
	ic.op = paint.NewImageOp(img)
	ic.imgSize = sz
	ic.imgColor = color
	return ic.op
}

// coverageInk rasterises a glyph's coverage alone (bento).
var coverageInk = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}

// linearCoverage colours img, a glyph's coverage in its alpha, with c
// (bento). The texture is read as sRGB and blended in linear light, so
// a pixel's premultiplied value must be the sRGB of the linear colour
// times the coverage. Upstream multiplied in sRGB: a pixel half covered
// stored half the sRGB value, which reads as a fifth of the light, so a
// light glyph on a dark ground lost its edges (thin, uneven strokes at 1
// and 1.5 px a dp) where text, a path blended in linear light, kept
// them.
func linearCoverage(img *image.RGBA, c color.NRGBA) {
	lin := [3]float64{toLinear(c.R), toLinear(c.G), toLinear(c.B)}
	// One table per channel: a glyph has 256 levels of coverage at most.
	var table [256][4]uint8
	for cov := range 256 {
		a := float64(cov) / 255 * float64(c.A) / 255
		for i, l := range lin {
			table[cov][i] = uint8(math.Round(toSRGB(l*a) * 255))
		}
		table[cov][3] = uint8(math.Round(a * 255))
	}
	for i := 0; i+3 < len(img.Pix); i += 4 {
		t := table[img.Pix[i+3]]
		copy(img.Pix[i:i+4], t[:])
	}
}

func toLinear(v uint8) float64 {
	c := float64(v) / 255
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func toSRGB(c float64) float64 {
	switch {
	case c <= 0:
		return 0
	case c < 0.0031308:
		return 12.92 * c
	case c < 1:
		return 1.055*math.Pow(c, 1/2.4) - 0.055
	}
	return 1
}
