package ui

import (
	"image"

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
	h := gtx.Dp(24)
	macro := op.Record(gtx.Ops)
	fgtx := gtx
	fgtx.Constraints = layout.Exact(image.Pt(w, h))
	u.ActionTip(fgtx, "btn:search", "Search, say what to do, or paste a link", keymap.SearchEverywhere, kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
		return v.search.Layout(gtx, kit.Labelled("btn:search", func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Min
			border := theme.BorderLight
			if v.search.Hovered() {
				border = theme.TextFaint
			}
			kit.FillRoundRect(gtx, size, border, gtx.Dp(6))
			inner := image.Rectangle{Min: image.Pt(gtx.Dp(1), gtx.Dp(1)), Max: image.Pt(size.X-gtx.Dp(1), size.Y-gtx.Dp(1))}
			kit.FillRoundRectAt(gtx, inner, theme.Bg, gtx.Dp(5))
			return layout.Inset{Left: 8, Right: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
					cap := layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.Keycap(gtx, keymap.Spell("⇧")) })
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return kit.SmallIconColour(gtx, u.icons.Search, theme.IconInline, theme.TextFaint)
						}),
						kit.Hspace(theme.PadSmall),
						layout.Rigid(u.Area("search-field:words", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextFaint, "Search, say what to do, or paste a link").Layout)),
						layout.Flexed(1, layout.Spacer{}.Layout),
						cap, kit.Hspace(2), cap,
					)
				})
			})
		}))
	})
	call := macro.Stop()
	stack := op.Offset(image.Pt(x, -h/2)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	stack.Pop()
	return layout.Dimensions{Size: image.Pt(gap, 0)}
}
