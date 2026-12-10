package ui

import (
	"image"
	"math"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	searchFieldWidth  = 340
	searchFieldMargin = 24
)

const searchCapEnd = (capsuleHeight - 16) / 2

func (v *titleBarView) searchField(u *UI, gtx layout.Context) layout.Dimensions {
	gap := gtx.Constraints.Max.X
	v.fieldStart, v.fieldEnd = 0, 0
	w, margin := gtx.Dp(searchFieldWidth), gtx.Dp(searchFieldMargin)
	if gap < w+2*margin {
		return layout.Dimensions{Size: image.Pt(gap, 0)}
	}
	if v.search.Clicked(gtx) {
		u.openSearch()
	}
	x := (gap - w) / 2
	v.fieldStart, v.fieldEnd = v.gapStart+x, v.gapStart+x+w
	h := gtx.Dp(capsuleHeight)
	fieldR := h / 2
	macro := op.Record(gtx.Ops)
	fgtx := gtx
	fgtx.Constraints = layout.Exact(image.Pt(w, h))
	u.ButtonTip(fgtx, "btn:search", "Search, say what to do, or paste a link", &v.search, keymap.SearchEverywhere, kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
		dims := v.search.Layout(gtx, kit.Labelled("btn:search", func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Min
			if v.search.Hovered() {
				kit.RimFaceEdge(gtx, image.Rectangle{Max: size}, fieldR, kit.BarSearchFill(), theme.BorderLight)
			} else {
				kit.RimFace(gtx, image.Rectangle{Max: size}, fieldR, kit.BarSearchFill())
			}
			glass, _ := iconInkInset(u.icons.Search, gtx.Dp(theme.IconInline))
			left := gtx.Metric.PxToDp(gtx.Dp(searchCapEnd) - int(math.Round(float64(glass))))
			words := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextFaint, "Search, say what to do, or paste a link")
			return layout.Inset{Left: left, Right: searchCapEnd}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
				cap := layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.Keycap(gtx, keymap.Spell("⇧")) })
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return inkMiddleIcon(gtx, u.icons.Search, theme.IconInline, theme.TextFaint)
					}),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.OnXMiddleOf(gtx, words, size.Y, u.Area("search-field:words", words.Layout))
					}),
					layout.Flexed(1, layout.Spacer{}.Layout),
					cap, kit.Hspace(theme.PadSmall), cap,
				)
			})
		}))
		u.RingAround(gtx, &v.search.Clickable, dims.Size, fieldR)
		return dims
	})
	call := macro.Stop()
	stack := op.Offset(image.Pt(x, -h/2)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	stack.Pop()
	return layout.Dimensions{Size: image.Pt(gap, 0)}
}
