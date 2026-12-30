package codeview

import (
	"image"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	commentTextPadX  unit.Dp = 14
	commentTextPadY  unit.Dp = 12
	commentButtonPad unit.Dp = 10
	commentTextMin   unit.Dp = 68
	commentTextMax   unit.Dp = 224
)

func (u *CodeView) CommentBox(gtx layout.Context, b uiview.CommentBox) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.writePreviewBar(gtx, b.ID, uiview.NotePlace{}, b.Preview)
		}),
		kit.Vspace(theme.PadSmall+2),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Area(b.ID+":card", func(gtx layout.Context) layout.Dimensions { return u.commentCard(gtx, b) })(gtx)
		}),
	)
}

func (u *CodeView) commentCard(gtx layout.Context, b uiview.CommentBox) layout.Dimensions {
	return layout.Background{}.Layout(gtx, u.commentCardFace, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.commentText(gtx, b) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if b.Ask == nil {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: commentTextPadX, Right: commentButtonPad, Bottom: commentButtonPad}.Layout(gtx, b.Ask)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: commentTextPadX, Right: commentButtonPad, Bottom: commentButtonPad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					row := append([]layout.FlexChild{layout.Flexed(1, b.Refused), kit.Hspace(theme.Pad)}, b.Buttons...)
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, row...)
				})
			}),
		)
	})
}

func (u *CodeView) commentText(gtx layout.Context, b uiview.CommentBox) layout.Dimensions {
	return layout.Inset{Left: commentTextPadX, Right: commentTextPadX, Top: commentTextPadY, Bottom: commentTextPadY}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, gtx.Dp(commentTextMin))
		if b.Preview.Preview {
			defer u.pastedFiles(b.ID, b.Preview, b.Text)()
			return u.previewText(gtx, b.ID, uiview.NotePlace{}, b.Text, b.Open)
		}
		return u.fieldWithProblem(gtx, b.ID, b.Preview, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = gtx.Dp(commentTextMin)
			gtx.Constraints.Max.Y = gtx.Dp(commentTextMax)
			return b.Field(gtx)
		})
	})
}

func (u *CodeView) commentCardFace(gtx layout.Context) layout.Dimensions {
	size := gtx.Constraints.Min
	fill := kit.WellFill(gtx)
	if theme.Current() == theme.Light {
		fill = theme.Bg
	}
	r := min(gtx.Dp(theme.RadiusGroup), size.Y/2)
	kit.FillRoundRect(gtx, size, fill, r)
	u.Strokes.Rrect(gtx, image.Rectangle{Max: size}, r, 1, kit.SurfaceEdge())
	return layout.Dimensions{Size: size}
}
