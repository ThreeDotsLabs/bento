package settingsview

import (
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	setUpBandWords = "Or let the Concierge set this up: it asks you questions, then you approve everything at once."
	setUpBandLabel = "Set Up with the Concierge…"
)

func (u *SettingsView) setUpBand(gtx layout.Context, c *widget.Clickable, id string) layout.Dimensions {
	why := u.SetUpWhy()
	if c.Clicked(gtx) && why == "" {
		u.CloseDialog()
		u.SetUpWithConcierge()
	}
	return u.Area(id, func(gtx layout.Context) layout.Dimensions {
		return u.BoxPadded(gtx, theme.BorderLight, theme.Surface, theme.Pad, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, setUpBandWords)
							l.MaxLines = 2
							return l.Layout(gtx)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if why == "" {
								return layout.Dimensions{}
							}
							return layout.Inset{Top: 2}.Layout(gtx, u.Area(id+":why", u.NoteColour(why, uiview.SbAmber())))
						}),
					)
				}),
				kit.Hspace(12),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if why != "" {
						return u.DisabledButton(gtx, "btn:"+id, setUpBandLabel, why)
					}
					return u.Button(gtx, c, "btn:"+id, setUpBandLabel, false)
				}),
			)
		})
	})(gtx)
}
