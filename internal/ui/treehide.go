package ui

import (
	"fmt"
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) HideIcon(k uiview.HideKind) *widget.Icon {
	switch k {
	case uiview.HideGenerated:
		return u.icons.Generated
	case uiview.HideIdentical:
		return u.icons.Copies
	}
	return u.icons.Tick
}

func (u *UI) FitText(gtx layout.Context, room int, texts ...string) string {
	gtx.Constraints = layout.Constraints{Max: image.Pt(1<<20, gtx.Constraints.Max.Y)}
	for _, t := range texts[:len(texts)-1] {
		rec := op.Record(gtx.Ops)
		l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, t)
		l.MaxLines = 1
		dims := l.Layout(gtx)
		rec.Stop()
		if dims.Size.X <= room {
			return t
		}
	}
	return texts[len(texts)-1]
}

func (u *UI) HideChip(gtx layout.Context, c *widget.Clickable, id, name string, kind *widget.Icon, n int, hidden bool, detail shipview.ChipDetail) layout.Dimensions {
	state, verb := "shown", "hide"
	if hidden {
		state, verb = "hidden", "show"
	}
	tip := fmt.Sprintf("%s files: %d %s. Click to %s.", name, n, state, verb)
	return u.TextTip(gtx, id, tip, func(gtx layout.Context) layout.Dimensions {
		return u.ChipBox(gtx, c, id, hidden, func(gtx layout.Context, colour color.NRGBA) layout.Dimensions {
			ic, eye, count := u.icons.Eye, theme.TextFaint, theme.TextDim
			if hidden {
				ic, eye, count = u.icons.EyeOff, theme.Accent, theme.TextDim
			}
			if detail != shipview.ChipNames {
				ic = kind
			}
			children := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return kit.SmallIconColour(gtx, ic, 12, eye) }),
			}
			if detail == shipview.ChipNames {
				children = append(children, kit.Hspace(4), layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, colour, name).Layout))
			}
			number := layout.Widget(func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} })
			if detail != shipview.ChipIcons {
				children = append(children, kit.Hspace(4))
				number = u.Label(theme.FontUI, theme.TextSizeSmall, count, fmt.Sprint(n)).Layout
			}
			children = append(children, layout.Rigid(kit.LabelledBox(fmt.Sprintf("%s:%s:%d", id, state, n), number)))
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
		})
	})
}

func (u *UI) HiddenHint(gtx layout.Context, id string, n int) layout.Dimensions {
	if n == 0 {
		return layout.Dimensions{}
	}
	full := fmt.Sprintf("%s:%d", id, n)
	sentence := kit.Plural(n, "file", "files") + " here hidden by the chips above: the Hidden row lists them"
	return layout.Inset{Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.TextTip(gtx, full, sentence, kit.LabelledBox(full, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.SmallIconColour(gtx, u.icons.Filter, 11, theme.TextFaint)
				}),
				kit.Hspace(2),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, uiview.Itoa(n)).Layout),
			)
		}))
	})
}
