package ui

import (
	"context"
	"errors"
	"image"
	"regexp"
	"strings"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) SetDiagramSource(s uiview.DiagramSource) { u.diagrams = s }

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

func (u *UI) MdDiagram(gtx layout.Context, id, src string) layout.Dimensions {
	scale := gtx.Metric.PxPerDp
	img, err, ok := u.diagrams.Diagram(src, scale, theme.Current() == theme.Dark)
	if !ok || err != nil || img == nil {
		note, colour := "Drawing diagram…", theme.TextDim
		if ok {
			note, colour = diagramNote(diagramWhy(err)), theme.Danger
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.MdCode(gtx, id, "mermaid", src) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 3}.Layout(gtx, kit.LabelledBox("md-diagram-note", u.Said(theme.TextSizeSmall, colour, note, "md-diagram-note-said", 6)))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if ok {
					return layout.Dimensions{}
				}
				return u.LoadLine(gtx, "md-diagram-wait:"+id, kit.Load{What: "mermaid is drawing the diagram", Op: "load/diagram"})
			}),
		)
	}
	return u.Box(gtx, theme.Border, theme.Bg, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(theme.Pad).Layout(gtx, kit.LabelledBox("md-diagram", func(gtx layout.Context) layout.Dimensions {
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

func diagramNote(why string) string {
	if strings.HasPrefix(why, "mermaid said: ") {
		return "Diagram not drawn. " + why
	}
	return "Diagram not drawn: " + why
}

var parseError = regexp.MustCompile(`Parse error on line (\d+):`)

var sourcePointer = regexp.MustCompile(`(?m)^[ ~-]*\^[ ~-]*$`)

func diagramWhy(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "mermaid didn't draw it in time."
	}
	text := err.Error()
	if m := parseError.FindStringSubmatchIndex(text); m != nil {
		head := "line " + text[m[2]:m[3]] + " doesn't parse."
		rest := text[m[1]:]
		if p := sourcePointer.FindStringIndex(rest); p != nil {
			rest = rest[p[1]:]
		} else {
			rest = ""
		}
		if why := said.Why(rest); why != "" {
			return head + " mermaid said: " + why
		}
		return head
	}
	if why := said.Why(text); why != "" {
		return "mermaid said: " + why
	}
	return said.Of(err)
}
