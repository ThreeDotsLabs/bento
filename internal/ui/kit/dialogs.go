package kit

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *Kit) Surface(gtx layout.Context, radius int, content layout.Widget) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			r := image.Rectangle{Max: gtx.Constraints.Min}
			for i := 1; i <= 4; i++ {
				sr := r.Add(image.Pt(0, 4*i)).Inset(-2 * i)
				FillRoundRectAt(gtx, sr, theme.Shadow, radius+i)
			}
			rr := clip.RRect{Rect: r, SE: radius, SW: radius, NE: radius, NW: radius}
			FillRoundRectAt(gtx, r, theme.Popup, radius)
			u.Strokes.Rrect(gtx, rr.Rect, radius, 1, theme.BorderLight)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		content,
	)
}
