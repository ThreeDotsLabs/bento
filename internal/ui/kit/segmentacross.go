package kit

import (
	"image"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type Segment struct {
	Click            *widget.Clickable
	ID               string
	On               bool
	Name             string
	Count, CountSays string
	Why              string
}

func (u *Kit) SegmentedAcross(gtx layout.Context, size ControlSize, segs ...Segment) layout.Dimensions {
	h, in := gtx.Dp(size.Height()), gtx.Dp(ControlInset)
	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, h))
	WellFace(gtx, gtx.Constraints.Min)
	children := make([]layout.FlexChild, 0, len(segs))
	for _, s := range segs {
		children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return u.segmentAcross(gtx, size, h, s)
		}))
	}
	layout.UniformInset(ControlInset).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, h-2*in))
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, children...)
	})
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, h)}
}

func (u *Kit) SegmentsFit(gtx layout.Context, size ControlSize, segs ...Segment) bool {
	if len(segs) == 0 {
		return true
	}
	mg := gtx.Disabled()
	mg.Constraints = layout.Constraints{Max: image.Pt(1<<20, gtx.Constraints.Max.Y)}
	m := op.Record(gtx.Ops)
	defer m.Stop()
	room := (gtx.Constraints.Max.X-2*gtx.Dp(ControlInset))/len(segs) - 2*gtx.Dp(theme.PadSmall)
	for _, s := range segs {
		w := u.Label(theme.FontUIBold, size.Words(), theme.Text, s.Name).Layout(mg).Size.X
		if s.Count != "" {
			w += gtx.Dp(theme.PadSmall) + u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, s.Count).Layout(mg).Size.X
		}
		if w > room {
			return false
		}
	}
	return true
}

func (u *Kit) segmentAcross(gtx layout.Context, size ControlSize, h int, s Segment) layout.Dimensions {
	words := func(gtx layout.Context) layout.Dimensions {
		ink, font := theme.TextDim, theme.FontUIMedium
		switch {
		case s.Why != "":
			ink = theme.TextFaint
		case s.On:
			ink, font = theme.Text, theme.FontUIBold
		}
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.Label(font, size.Words(), ink, s.Name)
					l.MaxLines = 1
					return l.Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if s.Count == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						count := u.Area(s.ID+":count", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, s.Count).Layout)
						if s.CountSays == "" {
							return count(gtx)
						}
						return u.TextTip(gtx, s.ID+":count", s.CountSays, count)
					})
				}),
			)
		})
	}
	if s.Why != "" {
		return u.Tipped(gtx, s.ID+":disabled", s.Why, u.Area(s.ID+":disabled", func(gtx layout.Context) layout.Dimensions {
			if s.On {
				semantic.SelectedOp(true).Add(gtx.Ops)
				SegThumbFace(gtx, gtx.Constraints.Max, h, true, false, false)
			}
			return words(gtx)
		}))
	}
	c := s.Click
	return u.RingedInside(gtx, c, ControlPartCorner(gtx, h), func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, Labelled(s.ID, func(gtx layout.Context) layout.Dimensions {
			semantic.SelectedOp(s.On).Add(gtx.Ops)
			gtx.Constraints.Min = gtx.Constraints.Max
			SegThumbFace(gtx, gtx.Constraints.Min, h, s.On, c.Hovered(), u.Held(c, s.ID))
			return words(gtx)
		}))
	})
}
