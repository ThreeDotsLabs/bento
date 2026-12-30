package kit

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type Colour = color.NRGBA

func (u *Kit) Label(f font.Font, size unit.Sp, c color.NRGBA, s string) material.LabelStyle {
	return StyledLabel(u.Th, f, size, c, s)
}

func StyledLabel(th *theme.Theme, f font.Font, size unit.Sp, c color.NRGBA, s string) material.LabelStyle {
	l := material.Label(th.Theme, size, oswords.Say(s))
	l.Font = f
	l.Color = c
	l.MaxLines = 1
	l.NoLigatures = theme.IsMono(f)
	return l
}

func LabelledBox(id string, w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions { return LabelBox(gtx, id, w) }
}

func LabelBox(gtx layout.Context, id string, w layout.Widget) layout.Dimensions {
	m := op.Record(gtx.Ops)
	dims := w(gtx)
	call := m.Stop()
	m2 := gtx.Dp(2)
	defer clip.Rect{Min: image.Pt(-m2, -m2), Max: dims.Size.Add(image.Pt(m2, m2))}.Push(gtx.Ops).Pop()
	semantic.LabelOp(id).Add(gtx.Ops)
	call.Add(gtx.Ops)
	return dims
}

func Labelled(id string, w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		semantic.LabelOp(id).Add(gtx.Ops)
		return w(gtx)
	}
}

func (u *Kit) Area(id string, w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return AreaWith(gtx, u.Tag(id), id, w)
	}
}

func AreaWith(gtx layout.Context, tag event.Tag, id string, w layout.Widget) layout.Dimensions {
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

func (u *Kit) Tag(id string) event.Tag {
	t, ok := u.Tags[id]
	if !ok {
		t = new(int)
		u.Tags[id] = t
	}
	return t
}

func FillRect(gtx layout.Context, size image.Point, c color.NRGBA) {
	paint.FillShape(gtx.Ops, c, clip.Rect{Max: size}.Op())
}

func FillRectAt(gtx layout.Context, r image.Rectangle, c color.NRGBA) {
	paint.FillShape(gtx.Ops, c, clip.Rect(r).Op())
}

func Hline(c color.NRGBA) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		size := image.Pt(gtx.Constraints.Max.X, 1)
		FillRect(gtx, size, c)
		return layout.Dimensions{Size: size}
	}
}

func Hspace(d unit.Dp) layout.FlexChild {
	if i := int(d); float32(i) == float32(d) && i >= 0 && i < len(hspaces) {
		return hspaces[i]
	}
	return layout.Rigid(layout.Spacer{Width: d}.Layout)
}

func Vspace(d unit.Dp) layout.FlexChild {
	if i := int(d); float32(i) == float32(d) && i >= 0 && i < len(vspaces) {
		return vspaces[i]
	}
	return layout.Rigid(layout.Spacer{Height: d}.Layout)
}

var hspaces, vspaces = spacers()

func spacers() (h, v [33]layout.FlexChild) {
	for i := range h {
		h[i] = layout.Rigid(layout.Spacer{Width: unit.Dp(i)}.Layout)
		v[i] = layout.Rigid(layout.Spacer{Height: unit.Dp(i)}.Layout)
	}
	return h, v
}

func Fill(gtx layout.Context, c color.NRGBA) {
	paint.FillShape(gtx.Ops, c, clip.Rect{Max: gtx.Constraints.Max}.Op())
}

func Hbar(gtx layout.Context, height unit.Dp, fill color.NRGBA, content layout.Widget) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(height))
	gtx.Constraints = layout.Exact(size)
	if fill.A != 0 {
		FillRect(gtx, size, fill)
	}
	layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return content(gtx)
	})
	return layout.Dimensions{Size: size}
}
