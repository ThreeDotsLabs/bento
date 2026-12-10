package ui

import (
	"image"
	"image/color"
	"math"
	"sync"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type iconInkBox struct{ minX, minY, maxX, maxY float32 }

var iconInks sync.Map

func iconInk(ic *widget.Icon) iconInkBox {
	if r, ok := iconInks.Load(ic); ok {
		return r.(iconInkBox)
	}
	r := iconInkBox{0, 0, 1, 1}
	if src := kit.IconSource(ic); src != nil {
		if name, ok := outlineOf[src]; ok {
			r = pathInk(chromeIconPaths[name], 256)
		}
	}
	iconInks.Store(ic, r)
	return r
}

func pathInk(d string, box float32) iconInkBox {
	g := mustVector(d, box)
	r := iconInkBox{math.MaxFloat32, math.MaxFloat32, -math.MaxFloat32, -math.MaxFloat32}
	add := func(p f32.Point) {
		r.minX, r.minY = min(r.minX, p.X), min(r.minY, p.Y)
		r.maxX, r.maxY = max(r.maxX, p.X), max(r.maxY, p.Y)
	}
	var cur, start f32.Point
	for _, s := range g.segs {
		switch s.op {
		case 'M':
			cur, start = s.pts[0], s.pts[0]
			add(cur)
		case 'L':
			cur = s.pts[0]
			add(cur)
		case 'C':
			add(s.pts[2])
			add(cubicAt(cur, s.pts, 0.5))
			cur = s.pts[2]
		case 'Z':
			cur = start
		}
	}
	return iconInkBox{r.minX / box, r.minY / box, r.maxX / box, r.maxY / box}
}

func iconInkInset(ic *widget.Icon, s int) (left, right float32) {
	r := iconInk(ic)
	return r.minX * float32(s), (1 - r.maxX) * float32(s)
}

func inkMiddleIcon(gtx layout.Context, ic *widget.Icon, size unit.Dp, c color.NRGBA) layout.Dimensions {
	s := gtx.Dp(size)
	r := iconInk(ic)
	dy := -int(math.Round(float64(((r.minY+r.maxY)/2 - 0.5) * float32(s))))
	defer op.Offset(image.Pt(0, dy)).Push(gtx.Ops).Pop()
	kit.SmallIconColour(gtx, ic, size, c)
	return layout.Dimensions{Size: image.Pt(s, s)}
}

func iconGroupPads(gtx layout.Context, first, last *widget.Icon) (left, right int) {
	button, s := gtx.Dp(28), gtx.Dp(theme.IconToolbar)
	inL := (button - s) / 2
	inR := button - s - inL
	firstL, _ := iconInkInset(first, s)
	_, lastR := iconInkInset(last, s)
	left = gtx.Dp(capsulePad)
	room := float32(left+inL) + firstL
	right = int(math.Round(float64(room - float32(inR) - lastR)))
	return left, max(right, 0)
}
