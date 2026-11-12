package ui

import (
	"image"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) actionGroup(gtx layout.Context, id, name string, github bool, buttons ...layout.FlexChild) layout.Dimensions {
	return u.area(id, func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(80)
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !github {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.githubMark(gtx, theme.IconInline, theme.TextDim)
						})
					}),
					layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, name).Layout),
				)
			}),
			layout.Flexed(1, layout.Spacer{}.Layout),
		}
		children = append(children, buttons...)
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	})(gtx)
}

func (u *UI) githubMark(gtx layout.Context, size unit.Dp, c colour) layout.Dimensions {
	return labelledBox("icon:github", func(gtx layout.Context) layout.Dimensions {
		px := gtx.Dp(size)
		gtx.Constraints = layout.Exact(image.Pt(px, px))
		return githubMark.layout(gtx, px, c)
	})(gtx)
}

func (u *UI) tip(id string) *tooltip {
	if u.tips == nil {
		u.tips = map[string]*tooltip{}
	}
	t, ok := u.tips[id]
	if !ok {
		t = &tooltip{}
		u.tips[id] = t
	}
	return t
}

func (u *UI) tipped(gtx layout.Context, id, text string, w layout.Widget) layout.Dimensions {
	t := u.tip(id)
	dims := u.hoverArea(gtx, t, w)
	if t.showing(gtx.Now) {
		l := u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, text)
		l.MaxLines = 8
		u.tooltipBox(gtx, id, dims.Size, tipAbove, 320, l.Layout)
	}
	return dims
}

func (u *UI) actionTip(gtx layout.Context, id, title string, act keymap.Action, place tooltipPlace, w layout.Widget) layout.Dimensions {
	if title == "" {
		title = string(act)
		if info, ok := keymap.Lookup(act); ok {
			title = info.Label
		}
	}
	return u.tipWith(gtx, id, title, u.hint(act), place, w)
}

func (u *UI) tipWith(gtx layout.Context, id, title, hint string, place tooltipPlace, w layout.Widget) layout.Dimensions {
	t := u.tip(id)
	dims := u.hoverArea(gtx, t, w)
	if t.showing(gtx.Now) {
		u.tooltipBox(gtx, "tooltip:"+id, dims.Size, place, 320, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, title).Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if hint == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: 14}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, hint).Layout)
				}),
			)
		})
	}
	return dims
}
