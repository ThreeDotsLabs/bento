package kit

import (
	"cmp"
	"image"
	"image/color"

	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	ListPopupWidth         = 640
	ListPopupWide          = 760
	ListPopupTop           = 120
	ListSide       unit.Dp = 12
	ListRowSide            = ListSide - theme.PadSmall
	listEnd        unit.Dp = 6
	listUnder      unit.Dp = 40
	listMostRows           = 16
)

type ListPopup struct {
	ID         string
	Tag        event.Tag
	Top, Width int
	Above      layout.Widget
	Head       layout.Widget
	Rows       layout.Widget
	Foot       layout.Widget
}

func (u *Kit) ListPopup(gtx layout.Context, p ListPopup) {
	top, width := p.Top, p.Width
	if top == 0 {
		top = ListPopupTop
	}
	if width == 0 {
		width = ListPopupWidth
	}
	u.Overlay(gtx, layout.N, top, width, p.ID, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.Y = max(gtx.Constraints.Max.Y-gtx.Dp(listUnder), 0)
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		if p.Tag != nil {
			event.Op(gtx.Ops, p.Tag)
		}
		var children []layout.FlexChild
		if p.Above != nil {
			children = append(children, layout.Rigid(p.Above))
		}
		if p.Head != nil {
			children = append(children, layout.Rigid(p.Head), layout.Rigid(Hline(theme.BorderLight)))
		}
		if p.Rows != nil {
			children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = 0
				return p.Rows(gtx)
			}))
		}
		if p.Foot != nil {
			children = append(children, layout.Rigid(Hline(theme.BorderLight)), layout.Rigid(p.Foot))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func listBand(gtx layout.Context, w layout.Widget) layout.Dimensions {
	return layout.Inset{Left: ListSide, Right: ListSide, Top: theme.Pad, Bottom: theme.Pad}.Layout(gtx, w)
}

func (u *Kit) ListField(gtx layout.Context, magnifier *widget.Icon, field layout.Widget, end ...layout.Widget) layout.Dimensions {
	return listBand(gtx, func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return SmallIconColour(gtx, magnifier, theme.IconInline, theme.TextDim)
			}),
			Hspace(theme.Pad),
			layout.Flexed(1, field),
		}
		for _, w := range end {
			children = append(children, Hspace(theme.Pad), layout.Rigid(w))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	})
}

func ListEditor(es material.EditorStyle) layout.Widget {
	es.Font, es.TextSize = theme.FontUI, theme.TextSize
	es.Color, es.HintColor, es.SelectionColor = theme.Text, theme.TextFaint, theme.TextSelection
	return es.Layout
}

func (u *Kit) ListTitle(gtx layout.Context, w layout.Widget) layout.Dimensions {
	return layout.Inset{Left: ListSide, Right: ListSide, Top: 10}.Layout(gtx, w)
}

func (u *Kit) ListTitleWords(s string) material.LabelStyle {
	return u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, s)
}

func (u *Kit) ListHead(gtx layout.Context, id, text string) layout.Dimensions {
	return layout.Inset{Left: ListSide, Right: ListSide, Top: theme.Pad, Bottom: theme.PadSmall}.Layout(gtx,
		LabelledBox(id, u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, text).Layout))
}

func (u *Kit) ListEmpty(gtx layout.Context, id, says, way string) layout.Dimensions {
	return layout.Inset{Left: ListSide, Right: ListSide, Top: 12, Bottom: 14}.Layout(gtx, Labelled(id, func(gtx layout.Context) layout.Dimensions {
		line := func(ink color.NRGBA, s string) layout.FlexChild {
			l := u.Label(theme.FontUI, theme.TextSize, ink, s)
			l.MaxLines, l.LineHeightScale = 0, theme.Leading
			return layout.Rigid(l.Layout)
		}
		children := []layout.FlexChild{line(theme.TextDim, says)}
		if way != "" {
			children = append(children, Vspace(2), line(theme.Text, way))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}))
}

func (u *Kit) ListFoot(gtx layout.Context, place string, keys []FootKey, end ...layout.Widget) layout.Dimensions {
	return layout.Inset{Left: ListSide, Right: ListSide, Top: 7, Bottom: 7}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		least := u.FootHeight(gtx)
		children := []layout.FlexChild{layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			m := op.Record(gtx.Ops)
			dims := u.FootKeysOf(gtx, place, keys)
			call := m.Stop()
			h := max(dims.Size.Y, least)
			defer op.Offset(image.Pt(0, (h-dims.Size.Y)/2)).Push(gtx.Ops).Pop()
			call.Add(gtx.Ops)
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, h)}
		})}
		for i, w := range end {
			if i > 0 || len(keys) > 0 {
				children = append(children, Hspace(theme.Pad))
			}
			children = append(children, layout.Rigid(w))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	})
}

type ListScroll struct {
	List     layout.List
	Most     int
	followed int
}

func (s *ListScroll) most() int { return cmp.Or(s.Most, listMostRows) }

func (s *ListScroll) Restart() { s.List.Position, s.followed = layout.Position{}, 0 }

func (s *ListScroll) Longer(n int) bool {
	p := s.List.Position
	if p.Count == 0 {
		return n > s.most()
	}
	return p.Count < n || p.Offset > 0 || p.OffsetLast < 0
}

func (s *ListScroll) Page() int { return max(s.List.Position.Count-1, 1) }

func (u *Kit) ListRows(gtx layout.Context, s *ListScroll, n, chosen, first int, row layout.ListElement) layout.Dimensions {
	rowH, end := gtx.Dp(theme.MenuRowHeight), gtx.Dp(listEnd)
	rows := min(s.most(), max((gtx.Constraints.Max.Y-end-rowH/2)/rowH, 1))
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	gtx.Constraints.Min.Y = 0
	if n > rows {
		gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, end+rows*rowH+rowH/2)
	}
	if s.followed != chosen+1 {
		s.followed = chosen + 1
		switch {
		case chosen <= first:
			s.List.Position = layout.Position{}
		case s.List.Position.Count == 0 && chosen < rows:
		case chosen < n:
			ShowRow(&s.List, chosen, gtx.Constraints.Max.Y)
		}
	}
	s.List.Axis = layout.Vertical
	return LayoutList(gtx, &s.List, n, func(gtx layout.Context, i int) layout.Dimensions {
		var in layout.Inset
		if i == 0 {
			in.Top = listEnd
		}
		if i == n-1 {
			in.Bottom = listEnd
		}
		return in.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return row(gtx, i) })
	})
}

const listDetailShare = 60

func ListWords(gtx layout.Context, name, detail layout.Widget) layout.Dimensions {
	width, gap := gtx.Constraints.Max.X, gtx.Dp(theme.Pad)
	gtx.Constraints.Min = image.Point{}
	record := func(w int, draw layout.Widget) (op.CallOp, layout.Dimensions) {
		gtx := gtx
		gtx.Constraints.Max.X = max(w, 0)
		m := op.Record(gtx.Ops)
		dims := draw(gtx)
		return m.Stop(), dims
	}
	if detail == nil {
		call, n := record(width, name)
		call.Add(gtx.Ops)
		return layout.Dimensions{Size: image.Pt(width, n.Size.Y), Baseline: n.Baseline}
	}
	call, d := record(width*listDetailShare/100, detail)
	nameCall, n := record(width-d.Size.X-gap, name)
	nameCall.Add(gtx.Ops)
	y := (n.Size.Y - n.Baseline) - (d.Size.Y - d.Baseline)
	defer op.Offset(image.Pt(width-d.Size.X, y)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
	return layout.Dimensions{Size: image.Pt(width, n.Size.Y), Baseline: n.Baseline}
}
