package ui

import (
	"image"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/forge"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) ActionGroup(gtx layout.Context, id, name, site string, buttons ...layout.FlexChild) layout.Dimensions {
	return u.Area(id, func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(80)
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !uiview.HasHostMark(site) {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.HostMark(gtx, site, theme.IconInline, theme.TextDim)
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

func (u *UI) HostMark(gtx layout.Context, site string, size unit.Dp, c kit.Colour) layout.Dimensions {
	mark, label := githubMark, "icon:github"
	switch site {
	case forge.GitHubWords.Site:
	case uiview.GitLabSite:
		mark, label = gitlabMark, "icon:gitlab"
	default:
		return layout.Dimensions{}
	}
	return kit.LabelledBox(label, func(gtx layout.Context) layout.Dimensions {
		px := gtx.Dp(size)
		gtx.Constraints = layout.Exact(image.Pt(px, px))
		return mark.layout(gtx, px, c)
	})(gtx)
}
