package shipview

import (
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const saveIdentityLabel = "Save for Every Repository"

func identityWaits(name, email string) string {
	switch noName, noEmail := strings.TrimSpace(name) == "", strings.TrimSpace(email) == ""; {
	case noName && noEmail:
		return "Type a name and an email first"
	case noName:
		return "Type a name first"
	case noEmail:
		return "Type an email first"
	}
	return ""
}

func (u *ShipView) shipIdentity(gtx layout.Context, c *ShipCtx, fr *shipFactRow, id string, f core.RowFact) layout.Dimensions {
	save := fr.first.Clicked(gtx)
	for _, at := range []struct{ ed, other *widget.Editor }{{&fr.name, &fr.email}, {&fr.email, &fr.name}} {
		at.ed.ReadOnly = f.Saving
		for {
			ev, ok := at.ed.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.SubmitEvent); !ok {
				continue
			}
			if strings.TrimSpace(at.ed.Text()) != "" && strings.TrimSpace(at.other.Text()) == "" {
				gtx.Execute(key.FocusCmd{Tag: at.other})
				continue
			}
			save = true
		}
	}
	why := identityWaits(fr.name.Text(), fr.email.Text())
	if f.Saving {
		why = "Saving…"
	}
	if save && why == "" {
		u.Sink().Push(core.SaveGitIdentity{WorktreeID: c.Wt.ID, Name: fr.name.Text(), Email: fr.email.Text()})
	}
	words := func(id, s string, ink kit.Colour, lines int) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeNote, ink, s)
			l.MaxLines = lines
			return u.Area(id, l.Layout)(gtx)
		}
	}
	name := func(gtx layout.Context) layout.Dimensions {
		return u.identityField(gtx, id+":identity-name", &fr.name, "Name Surname")
	}
	email := func(gtx layout.Context) layout.Dimensions {
		return u.identityField(gtx, id+":identity-email", &fr.email, "name@example.com")
	}
	narrow := gtx.Constraints.Max.X < gtx.Dp(420)
	fields := func(gtx layout.Context) layout.Dimensions {
		if narrow {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(name), kit.Vspace(theme.PadSmall), layout.Rigid(email))
		}
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, layout.Flexed(1, name), kit.Hspace(theme.PadSmall), layout.Flexed(1, email))
	}
	button := func(gtx layout.Context) layout.Dimensions {
		if why != "" {
			return u.DisabledButton(gtx, id+":identity", saveIdentityLabel, why)
		}
		return u.Button(gtx, &fr.first, id+":identity", saveIdentityLabel, true)
	}
	return u.BoxPadded(gtx, theme.Batch, theme.WarnTint, theme.PadSmall+2, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		rows := []layout.FlexChild{
			layout.Rigid(words(id, f.Text, theme.Text, 3)),
			kit.Vspace(theme.PadSmall),
			layout.Rigid(fields),
			kit.Vspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = 0
				if narrow {
					return button(gtx)
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(button), kit.Hspace(theme.PadSmall), layout.Flexed(1, words(id+":identity-why", why, theme.TextDim, 2)))
			}),
		}
		if narrow && why != "" {
			rows = append(rows, kit.Vspace(4), layout.Rigid(words(id+":identity-why", why, theme.TextDim, 2)))
		}
		if f.Failed != "" {
			rows = append(rows, kit.Vspace(theme.PadSmall), layout.Rigid(words(id+":identity-failed", f.Failed, theme.Danger, 5)))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

func (u *ShipView) identityField(gtx layout.Context, id string, ed *widget.Editor, hint string) layout.Dimensions {
	u.TextField(ed, uiview.AreaPane)
	border := theme.BorderLight
	if gtx.Source.Focused(ed) {
		border = theme.Accent
	}
	return u.InputBox(gtx, border, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		es := material.Editor(u.Th.Theme, ed, hint)
		es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSizeNote, theme.Text, theme.TextFaint, theme.TextSelection
		return u.Area(id, es.Layout)(gtx)
	})
}
