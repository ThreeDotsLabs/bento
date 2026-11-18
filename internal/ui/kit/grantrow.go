package kit

import (
	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const RevokeWord = "Revoke"

type GrantRow struct {
	Id, RevokeID string
	Says, Line   string
	Wider        bool
	Revoke       *widget.Clickable
}

func (u *Kit) RevokeButton(gtx layout.Context, c *widget.Clickable, id string) layout.Dimensions {
	return u.ButtonWith(gtx, c, id, ButtonPlain, ButtonSmall, u.ButtonLabel(ButtonSmall, RevokeWord))
}

func (u *Kit) GrantRowView(gtx layout.Context, r GrantRow) layout.Dimensions {
	says := func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, r.Says)
		l.MaxLines = 2
		return l.Layout(gtx)
	}
	return u.Area(r.Id, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !r.Wider {
								return says(gtx)
							}
							return u.CautionBefore(gtx, r.Id, says)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if r.Line == "" {
								return layout.Dimensions{}
							}
							l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, r.Line)
							l.MaxLines = 2
							return LabelledBox(r.Id+":line", l.Layout)(gtx)
						}),
					)
				}),
				Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if r.Revoke == nil {
						return layout.Dimensions{}
					}
					return u.RevokeButton(gtx, r.Revoke, r.RevokeID)
				}),
			)
		})
	})(gtx)
}
