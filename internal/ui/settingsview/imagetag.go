package settingsview

import (
	"image"
	"image/color"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const imageTagGap unit.Dp = 4

func (u *SettingsView) imageTag(id, tag string, size unit.Sp) layout.Widget {
	return u.Area(id, func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontMono, size, theme.TextDim, tag)
		l.MaxLines = 0
		return l.Layout(gtx)
	})
}

func (u *SettingsView) wordsThenTag(id, words, tag string, size unit.Sp, ink color.NRGBA, end layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		type part struct {
			call op.CallOp
			dims layout.Dimensions
		}
		record := func(width int, w layout.Widget) part {
			if w == nil {
				return part{}
			}
			g := gtx
			g.Constraints.Min = image.Point{}
			g.Constraints.Max.X = max(width, 0)
			m := op.Record(gtx.Ops)
			d := w(g)
			return part{m.Stop(), d}
		}
		place := func(p part, at image.Point) {
			st := op.Offset(at).Push(gtx.Ops)
			p.call.Add(gtx.Ops)
			st.Pop()
		}
		above := func(p part) int { return p.dims.Size.Y - p.dims.Baseline }
		maxW, gap := gtx.Constraints.Max.X, gtx.Dp(imageTagGap)
		last := record(maxW, end)
		room := maxW
		if last.dims.Size.X > 0 {
			room -= last.dims.Size.X + gtx.Dp(8)
		}
		w := record(room, u.Area(id, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, size, ink, words)
			l.MaxLines = 0
			return l.Layout(gtx)
		}))
		line := []part{w}
		var under part
		if tag != "" {
			dot := record(room, u.Label(theme.FontUI, size, ink, "·").Layout)
			t := record(maxW, u.imageTag(id+"-tag", tag, size))
			if w.dims.Size.X+gap+dot.dims.Size.X+gap+t.dims.Size.X <= room {
				line = append(line, dot, t)
			} else {
				under = t
			}
		}
		top := above(last)
		for _, p := range line {
			top = max(top, above(p))
		}
		height, x := 0, 0
		for i, p := range line {
			if i > 0 {
				x += gap
			}
			place(p, image.Pt(x, top-above(p)))
			x += p.dims.Size.X
			height = max(height, top-above(p)+p.dims.Size.Y)
		}
		if last.dims.Size.X > 0 {
			place(last, image.Pt(maxW-last.dims.Size.X, top-above(last)))
			height = max(height, top-above(last)+last.dims.Size.Y)
		}
		if under.dims.Size.Y > 0 {
			place(under, image.Pt(0, height))
			height += under.dims.Size.Y
		}
		return layout.Dimensions{Size: image.Pt(maxW, height), Baseline: height - top}
	}
}

func builtAgo(t time.Time) string {
	if t.IsZero() {
		return "just now"
	}
	return core.FormatAge(t, time.Now())
}
