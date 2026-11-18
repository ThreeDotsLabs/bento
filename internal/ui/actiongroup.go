package ui

import (
	"image"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) ActionGroup(gtx layout.Context, id, name string, github bool, buttons ...layout.FlexChild) layout.Dimensions {
	return u.Area(id, func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(80)
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !github {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.GithubMark(gtx, theme.IconInline, theme.TextDim)
						})
					}),
					layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, name).Layout),
				)
			}),
			layout.Flexed(1, layout.Spacer{}.Layout),
		}
		children = append(children, buttons...)
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	})(gtx)
}

func (u *UI) GithubMark(gtx layout.Context, size unit.Dp, c kit.Colour) layout.Dimensions {
	return kit.LabelledBox("icon:github", func(gtx layout.Context) layout.Dimensions {
		px := gtx.Dp(size)
		gtx.Constraints = layout.Exact(image.Pt(px, px))
		return githubMark.layout(gtx, px, c)
	})(gtx)
}
