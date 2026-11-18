package settingsview

import (
	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *SettingsView) NowButton(gtx layout.Context, c *widget.Clickable, id, label string) layout.Dimensions {
	return u.nowPill(gtx, c, id, label, false)
}

func (u *SettingsView) NowButtonBusy(gtx layout.Context, c *widget.Clickable, id, label string) layout.Dimensions {
	return u.nowPill(gtx, c, id+":busy", label, true)
}

func (u *SettingsView) nowPill(gtx layout.Context, c *widget.Clickable, id, label string, busy bool) layout.Dimensions {
	return u.Ringed(gtx, c, kit.RingPill, func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					size := gtx.Constraints.Min
					r := size.Y / 2
					if held, over := u.Held(c, id), c.Hovered(); !busy && (held || over) {
						kit.FillRoundRect(gtx, size, kit.StateFill(theme.Hover, theme.Hover, theme.Pressed, held, over), r)
					}
					u.StrokeRoundRect(gtx, size, theme.BorderLight, r)
					return layout.Dimensions{Size: size}
				},
				func(gtx layout.Context) layout.Dimensions {
					ink := theme.Text
					if busy {
						ink = theme.TextDim
					}
					word := kit.LabelledBox(id+":pill", u.Label(theme.FontUIMedium, theme.TextSize, ink, label).Layout)
					return layout.Inset{Left: 14, Right: 14, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						if !busy {
							return word(gtx)
						}
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.Loader(theme.TextDim, uiview.LoaderRegular)),
							kit.Hspace(6),
							layout.Rigid(word),
						)
					})
				},
			)
		}))
	})
}

const nowNoteText = "Rounded buttons act at once, outside the window's Undo."

func (u *SettingsView) nowNote(gtx layout.Context) layout.Dimensions {
	l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, nowNoteText)
	l.MaxLines = 0
	return u.Area("settings:now-note", l.Layout)(gtx)
}
