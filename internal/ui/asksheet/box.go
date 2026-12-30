package asksheet

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type Place uint8

const (
	Hung Place = iota
	Centred
	HeldByTop
)

const boxMargin unit.Dp = 32

type Box struct {
	ID    string
	Width unit.Dp
	Place Place
	Top   int
	Tag   event.Tag
}

func (b Box) top(gtx layout.Context, win image.Point) int {
	switch {
	case b.Place == HeldByTop:
		return max(win.Y/16, gtx.Dp(20))
	case b.Top > 0:
		return b.Top
	}
	return gtx.Dp(SheetTop)
}

func (b Box) room(gtx layout.Context, win image.Point) int {
	if b.Place == Centred {
		return max(win.Y-gtx.Dp(40), 0)
	}
	return max(win.Y-b.top(gtx, win)-gtx.Dp(20), gtx.Dp(160))
}

func (b Box) At(gtx layout.Context, win, size image.Point) image.Point {
	x := (win.X - size.X) / 2
	if b.Place == Centred {
		return image.Pt(x, (win.Y-size.Y)/2)
	}
	return image.Pt(x, b.top(gtx, win))
}

func (b Box) Layout(k *kit.Kit, m *menus.Menus, gtx layout.Context, s *Sheet, a *Ask) layout.Dimensions {
	a.Own = true
	win := gtx.Constraints.Max
	w := min(gtx.Dp(b.Width), win.X-gtx.Dp(boxMargin))
	g := gtx
	g.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, b.room(gtx, win))}
	rec := op.Record(gtx.Ops)
	dims := k.Surface(g, g.Dp(theme.RadiusWindow), kit.Labelled(b.ID, func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		if b.Tag != nil {
			event.Op(gtx.Ops, b.Tag)
		}
		return Pad(k, gtx, func(gtx layout.Context) layout.Dimensions {
			dims, _ := s.Layout(m, gtx, a)
			return dims
		})
	}))
	call := rec.Stop()
	defer op.Offset(b.At(gtx, win, dims.Size)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
	return dims
}

func Scrim(k *kit.Kit, gtx layout.Context, id string) {
	win := gtx.Constraints.Max
	paint.FillShape(gtx.Ops, theme.Overlay, clip.Rect{Max: win}.Op())
	k.Area(id+":scrim", func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: win} })(gtx)
}
