package ui

import (
	"fmt"
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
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

func (u *UI) HiddenHint(gtx layout.Context, id string, n int) layout.Dimensions {
	if n == 0 {
		return layout.Dimensions{}
	}
	full := fmt.Sprintf("%s:%d", id, n)
	sentence := kit.Plural(n, "file", "files") + " hidden by the filters above (listed in Hidden)"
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
