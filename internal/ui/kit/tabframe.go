package kit

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	TabEdge        unit.Dp = 24
	TabTop         unit.Dp = 18
	TabFoot        unit.Dp = 24
	TabHeadGap     unit.Dp = 14
	TabSectionGap  unit.Dp = 22
	TabSectionFoot unit.Dp = 8
	tabTitleRoom   unit.Dp = 280
)

type TabHead struct {
	ID      string
	Title   string
	TitleW  layout.Widget
	Lead    string
	LeadInk Colour
	Actions layout.Widget
}

func (u *Kit) TabHeadView(gtx layout.Context, h TabHead) layout.Dimensions {
	title := h.TitleW
	if title == nil {
		l := u.Label(theme.FontUIBold, theme.TextSizeDisplay, theme.Text, h.Title)
		l.MaxLines = 2
		title = l.Layout
	}
	title = u.Area("tab-title:"+h.ID, title)
	lead := func(gtx layout.Context) layout.Dimensions {
		if h.Lead == "" {
			return layout.Dimensions{}
		}
		ink := h.LeadInk
		if ink.A == 0 {
			ink = theme.TextDim
		}
		l := u.Label(theme.FontUI, theme.TextSize, ink, h.Lead)
		l.MaxLines, l.LineHeightScale = 0, theme.Leading
		return layout.Inset{Top: 4}.Layout(gtx, u.Area("tab-lead:"+h.ID, l.Layout))
	}
	return headWithEnd(gtx, title, lead, h.Actions)
}

func headWithEnd(gtx layout.Context, title, lead, end layout.Widget) layout.Dimensions {
	words := func(gtx layout.Context, titleMost int) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = 0
				gtx.Constraints.Max.X = max(titleMost, 0)
				return title(gtx)
			}),
			layout.Rigid(lead),
		)
	}
	room := gtx.Constraints.Max.X
	if end == nil {
		return words(gtx, room)
	}
	eg := gtx
	eg.Constraints.Min = image.Point{}
	m := op.Record(gtx.Ops)
	ed := end(eg)
	call := m.Stop()
	place := func(at image.Point) {
		defer op.Offset(at).Push(gtx.Ops).Pop()
		call.Add(gtx.Ops)
	}
	left := room - ed.Size.X - gtx.Dp(20)
	if left < gtx.Dp(tabTitleRoom) && ed.Size.X > 0 {
		top := words(gtx, room).Size.Y + gtx.Dp(10)
		place(image.Pt(0, top))
		return layout.Dimensions{Size: image.Pt(room, top+ed.Size.Y)}
	}
	d := words(gtx, left)
	line := gtx.Sp(theme.TextSizeDisplay) * 5 / 4
	place(image.Pt(room-ed.Size.X, max((line-ed.Size.Y)/2, 0)))
	return layout.Dimensions{Size: image.Pt(room, max(d.Size.Y, ed.Size.Y))}
}

func (u *Kit) TabSection(gtx layout.Context, id, head string, end layout.Widget) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUIBold, theme.TextSize, theme.Text, head)
			l.MaxLines = 1
			d := u.Area(id, l.Layout)(gtx)
			d.Size.X = gtx.Constraints.Max.X
			return d
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if end == nil {
				return layout.Dimensions{}
			}
			gtx.Constraints.Min = image.Point{}
			return end(gtx)
		}),
	)
}

func Group(gtx layout.Context, w layout.Widget) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			GroupFace(gtx, gtx.Constraints.Min)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			gtx.Constraints.Min.Y = 0
			return w(OnSurface(gtx))
		},
	)
}

func GroupPart(gtx layout.Context, first, last bool, w layout.Widget) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Min
			r := gtx.Dp(theme.RadiusGroup)
			face := image.Rectangle{Max: size}
			if !first {
				face.Min.Y -= 2 * r
			}
			if !last {
				face.Max.Y += 2 * r
			}
			defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
			FillRoundRectAt(gtx, face, GroupFillOn(gtx), r)
			return layout.Dimensions{Size: size}
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			gtx.Constraints.Min.Y = 0
			return w(OnSurface(gtx))
		},
	)
}

func PaneRowOver(held bool) color.NRGBA {
	t := float32(0.05)
	if held {
		t = 0.09
	}
	return theme.Mix(theme.Surface, theme.Text, t)
}

func PaneRowHair() color.NRGBA { return theme.Mix(theme.Surface, theme.Text, 0.10) }
