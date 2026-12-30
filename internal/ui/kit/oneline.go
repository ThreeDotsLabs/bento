package kit

import (
	"image"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget/material"
)

func OneLine(parts ...material.LabelStyle) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		type placed struct {
			call op.CallOp
			dims layout.Dimensions
			x    int
		}
		var room [4]placed
		all := room[:0]
		x, up, down := 0, 0, 0
		for _, l := range parts {
			g := gtx
			g.Constraints.Min = image.Point{}
			g.Constraints.Max.X = gtx.Constraints.Max.X - x
			if l.Text == "" || g.Constraints.Max.X <= 0 {
				continue
			}
			m := op.Record(gtx.Ops)
			d := l.Layout(g)
			all = append(all, placed{m.Stop(), d, x})
			x += d.Size.X
			if strings.HasSuffix(l.Text, " ") {
				x += gtx.Sp(l.TextSize / 4)
			}
			up, down = max(up, d.Size.Y-d.Baseline), max(down, d.Baseline)
		}
		for _, p := range all {
			off := op.Offset(image.Pt(p.x, up-(p.dims.Size.Y-p.dims.Baseline))).Push(gtx.Ops)
			p.call.Add(gtx.Ops)
			off.Pop()
		}
		size := gtx.Constraints.Constrain(image.Pt(x, up+down))
		return layout.Dimensions{Size: size, Baseline: size.Y - up}
	}
}
