package settingsview

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const newSpaceBand = "new-space:set-up"

const (
	setUpBandWords = "Describe your setup to the Concierge and it proposes the space for you. You approve its changes first."
	setUpBandLabel = "Set Up with the Concierge…"
	setUpRowLine   = "It asks questions, then you approve its changes on one card."
)

const (
	conciergeLineWords = "Ask the Concierge to change any setting here."
	askConciergeLabel  = "Ask the Concierge…"
)

func (u *SettingsView) setUpBand(gtx layout.Context, c *widget.Clickable, id string, words func() string) layout.Dimensions {
	why := u.SetUpWhy()
	if c.Clicked(gtx) && why == "" {
		typed := words()
		u.handDraftToConcierge()
		u.SetUpNewSpaceWithConcierge(typed)
	}
	return u.Area(id, func(gtx layout.Context) layout.Dimensions {
		button := func(gtx layout.Context) layout.Dimensions {
			if why != "" {
				return u.DisabledButton(gtx, "btn:"+id, setUpBandLabel, why)
			}
			return u.Button(gtx, c, "btn:"+id, setUpBandLabel, false)
		}
		return kit.WordsThen(gtx, 12, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.Area(id+":words", func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, setUpBandWords)
					l.MaxLines = 2
					return l.Layout(gtx)
				})),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if why == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Top: 2}.Layout(gtx, u.Area(id+":why", u.NoteColour(why, uiview.SbAmber())))
				}),
			)
		}, button)
	})(gtx)
}

func (u *SettingsView) SetUpNewSpaceStop() event.Tag {
	if u.SetUpWhy() != "" {
		return u.GreyedTag("btn:" + newSpaceBand)
	}
	return &u.Settings.setUpNewSpace
}

func (u *SettingsView) setUpRow(gtx layout.Context, c *widget.Clickable, id, space string) layout.Dimensions {
	why := u.SetUpWhy()
	if c.Clicked(gtx) && why == "" {
		u.CloseDialog()
		u.SetUpSpaceWithConcierge(space)
	}
	return u.Area(id, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = 0
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if why != "" {
					return u.disabledRowButton(gtx, "btn:"+id, setUpBandLabel)
				}
				return u.rowButton(gtx, c, "btn:"+id, setUpBandLabel)
			}),
			kit.Vspace(4),
			layout.Rigid(u.NoteColour(setUpRowLine, theme.TextDim)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if why == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: 2}.Layout(gtx, u.Area(id+":why", u.NoteColour(why, uiview.SbAmber())))
			}),
		)
	})(gtx)
}

func (u *SettingsView) conciergeLine(gtx layout.Context, c *widget.Clickable) layout.Dimensions {
	const id = "settings:concierge-line"
	why := u.SetUpWhy()
	if c.Clicked(gtx) && why == "" {
		u.askConciergeAbout("")
	}
	return u.Area(id, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				kit.FillRect(gtx, gtx.Constraints.Min, theme.Surface)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 14, Right: 10, Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					button := func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min = image.Point{}
						if why != "" {
							return u.disabledRowButton(gtx, "btn:settings:ask-concierge", askConciergeLabel)
						}
						return u.rowButton(gtx, c, "btn:settings:ask-concierge", askConciergeLabel)
					}
					pair := func(gtx layout.Context) layout.Dimensions {
						return kit.WordsThen(gtx, 12, u.Area(id+":words", func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, conciergeLineWords)
									l.MaxLines, l.Alignment = 2, text.Middle
									return l.Layout(gtx)
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if why == "" {
										return layout.Dimensions{}
									}
									return layout.Inset{Top: 1}.Layout(gtx, u.Area(id+":why", u.NoteColour(why, uiview.SbAmber())))
								}),
							)
						}), button)
					}
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Spacing: layout.SpaceSides}.Layout(gtx, layout.Rigid(pair))
				})
			},
		)
	})(gtx)
}

func (u *SettingsView) askConciergeAbout(words string) {
	u.CloseDialog()
	u.AskConcierge(words)
}
