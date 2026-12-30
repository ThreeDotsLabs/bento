package asksheet

import (
	"image/color"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const ChordGap unit.Dp = 7

func FootButton(m *menus.Menus, b Button) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if b.Off != "" {
			face := m.Area(b.ID+":disabled", func(gtx layout.Context) layout.Dimensions {
				return layout.Background{}.Layout(gtx,
					func(gtx layout.Context) layout.Dimensions { return kit.GreyedButtonFace(gtx) },
					func(gtx layout.Context) layout.Dimensions {
						return kit.ButtonInset(kit.ButtonRegular).Layout(gtx, wordAndKey(m, b, kit.GreyedInk(), kit.GreyedInk()))
					})
			})
			return m.Tipped(gtx, "tooltip:"+b.ID, b.Off, func(gtx layout.Context) layout.Dimensions { return m.GreyedStop(gtx, b.ID, face) })
		}
		return m.ButtonWith(gtx, b.Click, b.ID, b.Kind, kit.ButtonRegular, ButtonWords(m, b))
	}
}

func ButtonWords(m *menus.Menus, b Button) func(color.NRGBA) layout.Widget {
	return func(ink color.NRGBA) layout.Widget {
		if b.Lost {
			ink = kit.NoticeBadInk()
		}
		chord := theme.TextDim
		switch b.Kind {
		case kit.ButtonPlain:
		case kit.ButtonDanger:
			chord = theme.Mix(ink, theme.Danger, 0.3)
		default:
			chord = theme.Mix(ink, theme.Accent, 0.3)
		}
		return wordAndKey(m, b, ink, chord)
	}
}

func wordAndKey(m *menus.Menus, b Button, ink, chord color.NRGBA) layout.Widget {
	word := m.Label(theme.FontUIMedium, theme.TextSize, ink, b.Label).Layout
	if b.Chord == "" {
		return word
	}
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(word),
			kit.Hspace(ChordGap),
			layout.Rigid(m.Label(theme.FontUI, theme.TextSizeSmall, chord, b.Chord).Layout),
		)
	}
}
