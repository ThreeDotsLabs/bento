package kit

import (
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"image"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

func (u *Kit) MaterialList(gtx layout.Context, l *widget.List, n int, row layout.ListElement) layout.Dimensions {
	done := false
	defer func() {
		if !done {
			RestartList(&l.List)
		}
	}()
	ls := material.List(u.Th.Theme, l)
	quietScrollbar(&ls)
	dims := ls.Layout(gtx, n, u.ringRows(&l.List, row))
	done = true
	u.ringInSight(gtx, &l.List, dims.Size)
	return dims
}

func (u *Kit) OverlayList(gtx layout.Context, l *widget.List, n int, row layout.ListElement) layout.Dimensions {
	done := false
	defer func() {
		if !done {
			RestartList(&l.List)
		}
	}()
	ls := material.List(u.Th.Theme, l)
	quietScrollbar(&ls)
	ls.AnchorStrategy = material.Overlay
	dims := ls.Layout(gtx, n, u.ringRows(&l.List, row))
	done = true
	u.ringInSight(gtx, &l.List, dims.Size)
	return dims
}

func (u *Kit) ringRows(l *layout.List, row layout.ListElement) layout.ListElement {
	u.ringAt = -1
	return func(gtx layout.Context, i int) layout.Dimensions {
		before, drawn := u.ringsAsked, u.Strokes.Rings
		dims := row(gtx, i)
		if u.ringsAsked > before || u.Strokes.Rings > drawn {
			u.ringAt = i
		}
		return dims
	}
}

func (u *Kit) ringInSight(gtx layout.Context, l *layout.List, size image.Point) {
	at := u.ringAt
	if u.ringRow == nil {
		u.ringRow = map[*layout.List]int{}
	}
	was, seen := u.ringRow[l]
	u.ringRow[l] = at
	if u.controlInSight(gtx, l, size, at >= 0) || at < 0 || seen && was == at {
		return
	}
	p := &l.Position
	switch {
	case at == p.First && p.Offset > 0:
		p.Offset = 0
	case at == p.First+p.Count-1 && p.OffsetLast < 0 && at > p.First:
		p.Offset -= p.OffsetLast
		p.BeforeEnd = true
	}
}

type ringSeen struct {
	focus event.Tag
	probe int
}

func (u *Kit) controlInSight(gtx layout.Context, l *layout.List, size image.Point, ringed bool) bool {
	if u.ringSeen == nil {
		u.ringSeen = map[*layout.List]*ringSeen{}
	}
	r := u.ringSeen[l]
	if r == nil {
		r = &ringSeen{}
		u.ringSeen[l] = r
	}
	pass := pointer.PassOp{}.Push(gtx.Ops)
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &r.probe)
	area.Pop()
	pass.Pop()
	if !ringed {
		r.focus = nil
		return false
	}
	tag, b, ok := gtx.Source.Focus()
	if !ok || tag == r.focus {
		return false
	}
	o, ok := gtx.Source.Origin(&r.probe)
	if !ok {
		gtx.Execute(op.InvalidateCmd{})
		return false
	}
	r.focus = tag
	view := image.Rectangle{Min: o.Round(), Max: o.Round().Add(size)}
	if l.Position.BeforeEnd {
		view.Max.Y -= gtx.Dp(u.listFade[l])
	}
	if b.Min.X < view.Min.X || b.Max.X > view.Max.X {
		return false
	}
	p := &l.Position
	switch {
	case b.Min.Y < view.Min.Y:
		p.Offset -= view.Min.Y - b.Min.Y
		p.BeforeEnd = true
	case b.Max.Y > view.Max.Y:
		p.Offset += min(b.Max.Y-view.Max.Y, b.Min.Y-view.Min.Y)
		p.BeforeEnd = true
	default:
		return false
	}
	gtx.Execute(op.InvalidateCmd{})
	return true
}

func (u *Kit) ListFades(l *layout.List, h unit.Dp) {
	if u.listFade == nil {
		u.listFade = map[*layout.List]unit.Dp{}
	}
	u.listFade[l] = h
}

func RestartList(l *layout.List) {
	*l = layout.List{
		Axis:          l.Axis,
		ScrollToEnd:   l.ScrollToEnd,
		Alignment:     l.Alignment,
		ScrollAnyAxis: l.ScrollAnyAxis,
		Gap:           l.Gap,
		Position:      l.Position,
	}
}

func LayoutList(gtx layout.Context, l *layout.List, n int, row layout.ListElement) layout.Dimensions {
	done := false
	defer func() {
		if !done {
			RestartList(l)
		}
	}()
	dims := l.Layout(gtx, n, row)
	done = true
	return dims
}

func ShowRow(l *layout.List, i, height int) {
	p := &l.Position
	last := p.First + p.Count - 1
	switch {
	case i < p.First || i == p.First && p.Offset > 0:
		p.First, p.Offset = i, 0
	case p.Count == 0 || i > last || i == last && p.OffsetLast < 0:
		p.First, p.Offset = i+1, -height
	}
}

func quietScrollbar(ls *material.ListStyle) {
	ls.ScrollbarStyle.Indicator.Color = theme.Mix(theme.BorderLight, theme.TextFaint, 0.45)
	ls.ScrollbarStyle.Indicator.HoverColor = theme.TextFaint
	ls.ScrollbarStyle.Track.MajorPadding = theme.RadiusGroup
}
