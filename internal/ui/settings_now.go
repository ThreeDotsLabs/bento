package ui

import (
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) nowButton(gtx layout.Context, c *widget.Clickable, id, label string) layout.Dimensions {
	return u.nowPill(gtx, c, id, label, false)
}

func (u *UI) nowButtonBusy(gtx layout.Context, c *widget.Clickable, id, label string) layout.Dimensions {
	return u.nowPill(gtx, c, id+":busy", label, true)
}

func (u *UI) nowPill(gtx layout.Context, c *widget.Clickable, id, label string, busy bool) layout.Dimensions {
	return u.ringed(gtx, c, ringPill, func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, labelled(id, func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					size := gtx.Constraints.Min
					r := size.Y / 2
					if held, over := u.held(c, id), c.Hovered(); !busy && (held || over) {
						fillRoundRect(gtx, size, stateFill(theme.Hover, theme.Hover, theme.Pressed, held, over), r)
					}
					u.strokeRoundRect(gtx, size, theme.BorderLight, r)
					return layout.Dimensions{Size: size}
				},
				func(gtx layout.Context) layout.Dimensions {
					ink := theme.Text
					if busy {
						ink = theme.TextDim
					}
					word := labelledBox(id+":pill", u.label(theme.FontUIMedium, theme.TextSize, ink, label).Layout)
					return layout.Inset{Left: 14, Right: 14, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						if !busy {
							return word(gtx)
						}
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.loader(theme.TextDim, loaderRegular)),
							hspace(6),
							layout.Rigid(word),
						)
					})
				},
			)
		}))
	})
}

const nowNoteText = "Rounded buttons act at once, outside the window's Undo."

func (u *UI) nowNote(gtx layout.Context) layout.Dimensions {
	l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, nowNoteText)
	l.MaxLines = 0
	return u.area("settings:now-note", l.Layout)(gtx)
}
