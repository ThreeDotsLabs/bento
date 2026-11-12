package ui

import (
	"image"
	"image/color"
	"math"

	"gioui.org/f32"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type colour = color.NRGBA

func f32Pt(x, y int) f32.Point { return f32.Pt(float32(x), float32(y)) }

func fill(gtx layout.Context, c color.NRGBA) {
	paint.FillShape(gtx.Ops, c, clip.Rect{Max: gtx.Constraints.Max}.Op())
}

func fillRect(gtx layout.Context, size image.Point, c color.NRGBA) {
	paint.FillShape(gtx.Ops, c, clip.Rect{Max: size}.Op())
}

func circle(gtx layout.Context, c f32.Point, r float32, col colour) {
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(f32.Pt(c.X+r, c.Y))
	p.Arc(f32.Pt(-r, 0), f32.Pt(-r, 0), 2*math.Pi)
	p.Close()
	paint.FillShape(gtx.Ops, col, clip.Outline{Path: p.End()}.Op())
}

func fillRectAt(gtx layout.Context, r image.Rectangle, c color.NRGBA) {
	paint.FillShape(gtx.Ops, c, clip.Rect(r).Op())
}

func clipRect(gtx layout.Context, size image.Point) clip.Stack {
	return clip.Rect{Max: size}.Push(gtx.Ops)
}

func hline(c color.NRGBA) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		size := image.Pt(gtx.Constraints.Max.X, 1)
		fillRect(gtx, size, c)
		return layout.Dimensions{Size: size}
	}
}

func vline(c color.NRGBA) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		size := image.Pt(1, gtx.Constraints.Max.Y)
		fillRect(gtx, size, c)
		return layout.Dimensions{Size: size}
	}
}

func vrule(c color.NRGBA, height unit.Dp) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		size := image.Pt(1, gtx.Dp(height))
		fillRect(gtx, size, c)
		return layout.Dimensions{Size: size}
	}
}

func (u *UI) label(f font.Font, size unit.Sp, c color.NRGBA, s string) material.LabelStyle {
	return styledLabel(u.th, f, size, c, s)
}

func styledLabel(th *theme.Theme, f font.Font, size unit.Sp, c color.NRGBA, s string) material.LabelStyle {
	l := material.Label(th.Theme, size, s)
	l.Font = f
	l.Color = c
	l.MaxLines = 1
	return l
}

func (u *UI) dim(s string) material.LabelStyle {
	return u.label(theme.FontUI, theme.TextSize, theme.TextDim, s)
}

func (u *UI) dot(gtx layout.Context, s core.Status, none bool) layout.Dimensions {
	return u.dotSized(gtx, s, none, theme.Dot)
}

func (u *UI) dotSized(gtx layout.Context, s core.Status, none bool, size unit.Dp) layout.Dimensions {
	return u.dotPulsing(gtx, s, none, size, 0)
}

func (u *UI) dotPulsing(gtx layout.Context, s core.Status, none bool, size unit.Dp, level float32) layout.Dimensions {
	d := gtx.Dp(size)
	pt := image.Pt(d, d)
	c := theme.StatusPulse(s, level)
	if none {
		c = theme.TextFaint
	}
	if none || theme.StatusHollow(s) {
		u.strokes.ellipse(gtx, pt, 1.5, c)
	} else {
		fillEllipse(gtx, image.Rectangle{Max: pt}, c)
	}
	if !none && theme.StatusPaused(s) {
		pauseBars(gtx, d)
	}
	return layout.Dimensions{Size: pt}
}

func pauseBars(gtx layout.Context, d int) {
	left, right := pauseBarRects(d)
	fillRectAt(gtx, left, theme.Bg)
	fillRectAt(gtx, right, theme.Bg)
}

func pauseBarRects(d int) (left, right image.Rectangle) {
	w, gap, h := max(d*3/20, 1), max(d/8, 1), d/2
	if (d-gap)%2 != 0 {
		gap++
	}
	if (d-h)%2 != 0 {
		h++
	}
	x, y := (d-2*w-gap)/2, (d-h)/2
	return image.Rect(x, y, x+w, y+h), image.Rect(x+w+gap, y, x+2*w+gap, y+h)
}

func (u *UI) pulsedDotWidget(s core.Status, none bool, level func(gtx layout.Context) float32) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return u.dotPulsing(gtx, s, none, theme.Dot, level(gtx))
	}
}

func (u *UI) dotWidget(s core.Status, none bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return u.dot(gtx, s, none)
	}
}

func labelledBox(id string, w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		m := op.Record(gtx.Ops)
		dims := w(gtx)
		call := m.Stop()
		m2 := gtx.Dp(2)
		defer clip.Rect{Min: image.Pt(-m2, -m2), Max: dims.Size.Add(image.Pt(m2, m2))}.Push(gtx.Ops).Pop()
		semantic.LabelOp(id).Add(gtx.Ops)
		call.Add(gtx.Ops)
		return dims
	}
}

func labelled(id string, w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		semantic.LabelOp(id).Add(gtx.Ops)
		return w(gtx)
	}
}

func (u *UI) area(id string, w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return areaWith(gtx, u.tag(id), id, w)
	}
}

func areaWith(gtx layout.Context, tag event.Tag, id string, w layout.Widget) layout.Dimensions {
	for {
		if _, ok := gtx.Event(pointer.Filter{Target: tag, Kinds: pointer.Press | pointer.Release | pointer.Cancel}); !ok {
			break
		}
	}
	m := op.Record(gtx.Ops)
	dims := w(gtx)
	call := m.Stop()
	defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, tag)
	semantic.LabelOp(id).Add(gtx.Ops)
	call.Add(gtx.Ops)
	return dims
}

func (u *UI) tag(id string) event.Tag {
	t, ok := u.tags[id]
	if !ok {
		t = new(int)
		u.tags[id] = t
	}
	return t
}

func (u *UI) clickRow(gtx layout.Context, c *widget.Clickable, id string, selected bool, height unit.Dp, content layout.Widget) layout.Dimensions {
	return u.clickRowFill(gtx, c, id, selected, theme.Selected, height, content)
}

func (u *UI) clickRowIn(gtx layout.Context, c *widget.Clickable, id string, selected bool, area focusArea, height unit.Dp, content layout.Widget) layout.Dimensions {
	fill := theme.SelectedInactive
	if u.focusArea == area {
		fill = theme.Selected
	}
	return u.clickRowFill(gtx, c, id, selected, fill, height, content)
}

func (u *UI) clickRowFill(gtx layout.Context, c *widget.Clickable, id string, selected bool, selectedFill color.NRGBA, height unit.Dp, content layout.Widget) layout.Dimensions {
	return u.clickRowBase(gtx, c, id, selected, selectedFill, colour{}, height, content)
}

func (u *UI) clickRowBase(gtx layout.Context, c *widget.Clickable, id string, selected bool, selectedFill, base color.NRGBA, height unit.Dp, content layout.Widget) layout.Dimensions {
	return c.Layout(gtx, labelled(id, func(gtx layout.Context) layout.Dimensions {
		size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(height))
		gtx.Constraints = layout.Exact(size)
		switch {
		case selected:
			fillRect(gtx, size, selectedFill)
		case u.held(c, id):
			fillRect(gtx, size, theme.Pressed)
		case c.Hovered():
			fillRect(gtx, size, theme.Hover)
		case base.A > 0:
			fillRect(gtx, size, base)
		}
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return content(gtx)
		})
	}))
}

func drawnWidth(gtx layout.Context, w layout.Widget) int {
	gtx.Constraints.Min.X = 0
	m := op.Record(gtx.Ops)
	d := w(gtx)
	m.Stop()
	return d.Size.X
}

func hspace(d unit.Dp) layout.FlexChild {
	return layout.Rigid(layout.Spacer{Width: d}.Layout)
}

func vspace(d unit.Dp) layout.FlexChild {
	return layout.Rigid(layout.Spacer{Height: d}.Layout)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-1] + "…"
}

func (u *UI) pill(gtx layout.Context, bg, fg color.NRGBA, s string) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			fillRoundRect(gtx, gtx.Constraints.Min, bg, gtx.Dp(theme.Radius))
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 7, Right: 7, Top: 2, Bottom: 2}.Layout(gtx,
				u.label(theme.FontUIBold, theme.TextSizeSmall, fg, s).Layout)
		},
	)
}

func hbar(gtx layout.Context, height unit.Dp, fill color.NRGBA, content layout.Widget) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(height))
	gtx.Constraints = layout.Exact(size)
	if fill.A != 0 {
		fillRect(gtx, size, fill)
	}
	layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return content(gtx)
	})
	return layout.Dimensions{Size: size}
}

func (u *UI) SetFiles(fsys files.FS) { u.fsys = fsys }

func (u *UI) home() string {
	if u.fsys == nil {
		return ""
	}
	home, _ := u.fsys.UserHomeDir()
	return home
}
