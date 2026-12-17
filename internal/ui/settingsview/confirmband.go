package settingsview

import (
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type ConfirmBand struct {
	ID, Title, Fact string
	Caution         bool
	No, Yes         string
	Under           *asksheet.Under
}

type ConfirmBandPress int

const (
	ConfirmNone ConfirmBandPress = iota
	ConfirmNo
	ConfirmYes
)

func (u *SettingsView) confirmBand(gtx layout.Context, b ConfirmBand) (layout.Dimensions, ConfirmBandPress) {
	w := &u.Settings.Win.Sp
	no, yes := w.Click(b.ID+":no"), w.Click(b.ID+":yes")
	press := ConfirmNone
	switch {
	case yes.Clicked(gtx):
		press = ConfirmYes
	case no.Clicked(gtx):
		press = ConfirmNo
	}
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	words := func(gtx layout.Context) layout.Dimensions {
		title := func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUIBold, theme.TextSize, theme.Text, b.Title)
			l.MaxLines = 0
			return u.Area(b.ID+":title", l.Layout)(gtx)
		}
		lines := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !b.Caution {
				return title(gtx)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 2, Right: 7}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.Caution(gtx, b.ID, kit.CautionSizeSmall)
					})
				}),
				layout.Flexed(1, title),
			)
		})}
		if b.Fact != "" {
			lines = append(lines, kit.Vspace(2), layout.Rigid(u.Area(b.ID+":reason", u.NoteColour(b.Fact, theme.TextDim))))
		}
		if b.Under != nil {
			id := b.ID + ":under:0"
			lines = append(lines, kit.Vspace(6), layout.Rigid(u.Area(id, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeNote, theme.Text, b.Under.Label).Layout),
					layout.Rigid(u.NoteColour(b.Under.Line, theme.TextDim)),
				)
			})))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
	}
	rec := op.Record(gtx.Ops)
	dims := u.Area(b.ID, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 10, Bottom: 10, Left: lookRowPadX, Right: lookRowPadX}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, words),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.Button(gtx, no, b.ID+":no", b.No, false)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.Button(gtx, yes, b.ID+":yes", b.Yes, true)
					})
				}),
			)
		})
	})(gtx)
	call := rec.Stop()
	kit.FillRoundRect(gtx, dims.Size, kit.GroupFill(), gtx.Dp(theme.RadiusGroup))
	call.Add(gtx.Ops)
	return dims, press
}

func (p *SpacePage) HeadingAsk(w layout.Widget, keys ...string) {
	top := unit.Dp(18)
	if len(p.Items) == 0 {
		top = 4
	}
	p.Add(top, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Bottom: 8}.Layout(gtx, w)
	}, keys...)
	p.NewGroup()
}
