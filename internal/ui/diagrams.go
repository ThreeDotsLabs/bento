package ui

import (
	"image"
	"strings"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type DiagramSource interface {
	Diagram(src string, scale float32, dark bool) (img image.Image, err error, ok bool)
}

func (u *UI) SetDiagramSource(s DiagramSource) { u.diagrams = s }

type diagramOps struct {
	ops   map[image.Image]paint.ImageOp
	bytes int
}

const diagramOpsBudget = 256 << 20

func (d *diagramOps) op(img image.Image) paint.ImageOp {
	if d.ops == nil {
		d.ops = map[image.Image]paint.ImageOp{}
	}
	o, ok := d.ops[img]
	if !ok {
		n := img.Bounds().Dx() * img.Bounds().Dy() * 4
		if d.bytes+n > diagramOpsBudget {
			clear(d.ops)
			d.bytes = 0
		}
		o = paint.NewImageOp(img)
		o.Filter = paint.FilterLinear
		d.ops[img] = o
		d.bytes += n
	}
	return o
}

func (u *UI) mdDiagram(gtx layout.Context, id, src string) layout.Dimensions {
	scale := gtx.Metric.PxPerDp
	img, err, ok := u.diagrams.Diagram(src, scale, theme.Current() == theme.Dark)
	if !ok || err != nil || img == nil {
		note, colour := "Drawing diagram…", theme.TextDim
		if ok {
			note, colour = "Diagram not drawn: "+firstLine(err), theme.Danger
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.mdCode(gtx, id, "mermaid", src) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 3}.Layout(gtx, labelledBox("md-diagram-note", u.label(theme.FontUI, theme.TextSizeSmall, colour, note).Layout))
			}),
		)
	}
	return u.box(gtx, theme.Border, theme.Bg, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(theme.Pad).Layout(gtx, labelledBox("md-diagram", func(gtx layout.Context) layout.Dimensions {
			b := img.Bounds().Size()
			k := min(1, float32(gtx.Constraints.Max.X)/float32(max(b.X, 1)))
			size := image.Pt(int(float32(b.X)*k), int(float32(b.Y)*k))
			defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
			defer op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(k, k))).Push(gtx.Ops).Pop()
			u.diagramOps.op(img).Add(gtx.Ops)
			paint.PaintOp{}.Add(gtx.Ops)
			return layout.Dimensions{Size: size}
		}))
	})
}

func firstLine(err error) string {
	if err == nil {
		return ""
	}
	s, _, _ := strings.Cut(err.Error(), "\n")
	return strings.TrimSpace(s)
}
