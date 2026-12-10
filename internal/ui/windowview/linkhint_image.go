package windowview

import (
	"image"
	"strconv"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/diffimage"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	imageCardW, imageCardH unit.Dp = 280, 180
	imageCardMinW          unit.Dp = 120
	imageCardSlow                  = 3 * time.Second
)

func (v *TermPane) imageCard(u *WindowView, gtx layout.Context, st *TermTag, ways []linkWay, lit int, size image.Point) layout.Dimensions {
	pad := gtx.Dp(theme.PadSmall)
	inner := gtx.Dp(6)
	w := min(gtx.Dp(imageCardW), size.X-2*pad-2*inner)
	if w < gtx.Dp(imageCardMinW) {
		return v.linkHintChip(u, gtx, ways, lit)
	}
	img := st.hoverImage
	pic, ok := u.TokenPicture(img.Key)
	if !ok {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(100 * time.Millisecond)})
	}
	caption := "Image " + strconv.Itoa(img.N)
	switch {
	case !ok && gtx.Now.Sub(st.hintSince) >= imageCardSlow:
		who := "the agent"
		if ag, found := u.State().AgentForPane(v.paneOf(st)); found {
			who = ag.Name
		}
		caption += " · reading " + who + "'s conversation…"
	case !ok:
	case pic.Image != nil:
		b := pic.Image.Bounds()
		caption += " · " + strconv.Itoa(b.Dx()) + "×" + strconv.Itoa(b.Dy())
	case pic.Missing:
		caption += " · the picture is gone"
	default:
		caption += " · can't be shown"
	}
	return kit.LabelBox(gtx, "term:image-card:"+caption, func(gtx layout.Context) layout.Dimensions {
		return v.imageCardBox(u, gtx, st, ways, lit, pic, ok, w, caption)
	})
}

func (v *TermPane) imageCardBox(u *WindowView, gtx layout.Context, st *TermTag, ways []linkWay, lit int, pic diffimage.Picture, ok bool, w int, caption string) layout.Dimensions {
	return u.Surface(gtx, gtx.Dp(theme.Radius), func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(unit.Dp(6)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return v.imageCardPicture(gtx, st, pic, ok, w)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 5, Left: 1}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, caption).Layout)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 2, Left: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return v.linkHintWays(u, gtx, ways, lit)
					})
				}),
			)
		})
	})
}

func (v *TermPane) imageCardPicture(gtx layout.Context, st *TermTag, pic diffimage.Picture, ok bool, w int) layout.Dimensions {
	h := gtx.Dp(imageCardH)
	if !ok || pic.Image == nil {
		box := image.Pt(w, h)
		kit.FillRoundRectAt(gtx, image.Rectangle{Max: box}, theme.Border, gtx.Dp(theme.Radius))
		return layout.Dimensions{Size: box}
	}
	if st.imageOpKey != st.hoverImage.Key {
		st.imageOp, st.imageOpKey = paint.NewImageOp(pic.Image), st.hoverImage.Key
	}
	gtx.Constraints = layout.Constraints{Max: image.Pt(w, h)}
	return widget.Image{Src: st.imageOp, Fit: widget.ScaleDown, Position: layout.NW}.Layout(gtx)
}
